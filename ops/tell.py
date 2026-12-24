#!/usr/bin/env python3
"""站点坏了时通知 Multica，每个站、每次故障只通知一次。只在 watch.yml 里、巡检失败之后运行。

通知过没有，看上一次有结果的运行：同一个站的任务失败了、并且这一步成功，才算通知过。
所以没发出去时这一步要失败，下次会再试。不打印通知地址和错误详情：日志是公开的。
"""
import json
import os
import subprocess
import sys
import urllib.request

STEP = "Tell Multica"


def told(runs, job):
    """runs: 从新到旧，每次运行的任务列表。上一次有结果时是不是已经通知过。"""
    for jobs in runs:
        for j in jobs:
            if j["name"] == job and j["conclusion"] in ("success", "failure"):
                return j["conclusion"] == "failure" and any(
                    s["name"] == STEP and s["conclusion"] == "success" for s in j["steps"]
                )
    return False


def api(path):
    return json.loads(subprocess.run(["gh", "api", path], check=True, capture_output=True, text=True).stdout)


def history(repo, this):
    for run in api(f"repos/{repo}/actions/workflows/watch.yml/runs?status=completed&branch=main&per_page=10")["workflow_runs"]:
        if run["id"] != this:
            yield api(f"repos/{repo}/actions/runs/{run['id']}/jobs?per_page=50")["jobs"]


def main():
    env = os.environ
    repo, site = env["GITHUB_REPOSITORY"], env["SITE"]
    if told(history(repo, int(env["GITHUB_RUN_ID"])), f"smoke ({site})"):
        print("这次故障已经通知过")
        return
    if not env.get("ALERT_URL"):
        sys.exit("没有填通知地址")
    run = f"{env['GITHUB_SERVER_URL']}/{repo}/actions/runs/{env['GITHUB_RUN_ID']}"
    body = json.dumps({"event": "site_down", "site": site, "run": run}).encode()
    try:
        request = urllib.request.Request(env["ALERT_URL"], body, {"Content-Type": "application/json"})
        urllib.request.urlopen(request, timeout=20).close()
    except (OSError, ValueError):
        sys.exit("通知没有发出去，下次再试")
    print("已通知")


if __name__ == "__main__":
    main()
