#!/usr/bin/env python3
"""从外面看一眼站点是不是好的。只读，不登录。
  SITE_URL=https://… ops/smoke.py

不打印地址：CI 的日志是公开的。
"""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request


class Stay(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


OPEN = urllib.request.build_opener(Stay)


def get(base, path):
    request = urllib.request.Request(base + path, headers={"User-Agent": "travelpaper-smoke"})
    try:
        with OPEN.open(request, timeout=15) as r:
            return r.status, r.headers, r.read(2_000_000)
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read(100_000)


def check(base):
    """返回不对的地方。"""
    bad = []
    for path in ("/api/v1/healthz", "/api/v1/readyz"):
        status, _, body = get(base, path)
        if status != 200 or b'"ok"' not in body:
            bad.append(f"{path} 返回 {status}")
    status, _, body = get(base, "/")
    asset = re.search(rb'src="(/assets/[^"]+\.js)"', body)
    if status != 200 or not asset:
        bad.append(f"首页返回 {status}，{'有' if asset else '没有'}脚本")
    else:
        status, headers, _ = get(base, asset.group(1).decode())
        if status != 200 or "javascript" not in headers.get("Content-Type", ""):
            bad.append(f"首页的脚本返回 {status}")
    status, _, body = get(base, "/api/v1/me")
    try:
        code = json.loads(body)["error"]["code"]
    except (ValueError, KeyError, TypeError):
        code = "不是约定的格式"
    if (status, code) != (401, "unauthenticated"):
        bad.append(f"没登录读 /api/v1/me 返回 {status}（{code}）")
    status, headers, _ = get(base, "/auth/login")
    if status != 302 or not (headers.get("Location") or "").startswith("https://"):
        bad.append(f"/auth/login 返回 {status}")
    return bad


def main():
    base = os.environ["SITE_URL"].rstrip("/")
    # 正在部署时会断一下：隔一会儿再看，连着三次都不对才算坏。
    for left in (2, 1, 0):
        try:
            bad = check(base)
        except OSError as e:
            bad = [f"连不上（{type(e).__name__}）"]
        if not bad:
            print("正常")
            return
        print("；".join(bad))
        if left:
            time.sleep(int(os.environ.get("SMOKE_WAIT", "40")))
    sys.exit(1)


if __name__ == "__main__":
    main()
