#!/usr/bin/env python3
"""自动合并低风险的 PR。由 automerge.yml 定时运行，用的是 main 上的这份代码，不执行 PR 里的任何东西。

一个 PR 要同时满足下面全部条件才合并，少一条就留给人：
  不是草稿，目标是 main，来自本仓库；作者是 TEAM_LOGIN；风险为「低」（risk.py）；
  gate.yml 对这个 PR 的最新提交跑过并且通过；REVIEWER_LOGIN 对最新提交给了通过，之后没有人要求修改；
  没有 `hold` 标签；今天自动合并的还不到 DAILY_LIMIT 个。
"""
import datetime
import json
import os
import subprocess
import sys

from risk import classify

DAILY_LIMIT = 5
LABEL = "auto-merged"


def api(path, *args):
    out = subprocess.run(["gh", "api", path, *args], check=True, capture_output=True, text=True).stdout
    return json.loads(out) if out.strip() else None


def pages(path):
    out = subprocess.run(
        ["gh", "api", "--paginate", "--slurp", path], check=True, capture_output=True, text=True
    ).stdout
    return [item for page in json.loads(out) for item in (page if isinstance(page, list) else page["workflow_runs"])]


STATUS = {"modified": "M", "added": "A", "removed": "D", "renamed": "R"}


def blocker(pr, files, reviews, runs, team, reviewer, repo):
    """为什么不能自动合并；可以就返回 None。"""
    head = pr["head"]["sha"]
    if pr["draft"] or pr["base"]["ref"] != "main":
        return "草稿，或目标不是 main"
    if (pr["head"]["repo"] or {}).get("full_name") != repo:
        return "来自别的仓库"
    if not team or pr["user"]["login"] != team:
        return "不是小队的账号开的"
    if any(label["name"] == "hold" for label in pr["labels"]):
        return "有 hold 标签"
    level, reasons = classify(
        [
            (f["filename"], STATUS.get(f["status"], "?"), f["additions"], f["deletions"], f.get("patch"))
            for f in files
        ]
    )
    if level != "low":
        return "；".join(reasons)
    if len(files) != pr["changed_files"]:
        return "文件列表不完整"
    # 不看「有没有一条叫 gate 的绿灯」：别的 PR、别的工作流也能在同一个提交上写一条。
    # 要的是 gate.yml 这个工作流、由这个 PR 触发、对着 main 的那一次；重跑过的以最后一次为准。
    mine = [
        r
        for r in runs
        if r["path"] == ".github/workflows/gate.yml"
        and r["event"] == "pull_request"
        and r["head_sha"] == head
        and any(p["number"] == pr["number"] and p["base"]["ref"] == "main" for p in r["pull_requests"])
    ]
    if not mine or max(mine, key=lambda r: r["id"])["conclusion"] != "success":
        return "gate 还没通过"
    latest = {}
    for r in reviews:
        if r["state"] in ("APPROVED", "CHANGES_REQUESTED", "DISMISSED"):
            latest[(r["user"] or {}).get("login")] = r
    if any(r["state"] == "CHANGES_REQUESTED" for r in latest.values()):
        return "有人要求修改"
    ok = latest.get(reviewer) if reviewer and reviewer != team else None
    if not ok or ok["state"] != "APPROVED" or ok["commit_id"] != head:
        return "审查员还没有通过最新的提交"
    return None


def merged_today(repo):
    day = datetime.datetime.now(datetime.timezone.utc).date().isoformat()
    found = api("search/issues", "-X", "GET", "-f", f"q=repo:{repo} is:pr is:merged label:{LABEL} merged:>={day}")
    return found["total_count"]


def consider(repo, number, team, reviewer, left):
    """处理一个 PR，合并了返回 True。"""
    pr = api(f"repos/{repo}/pulls/{number}")
    head = pr["head"]["sha"]
    why = blocker(
        pr,
        pages(f"repos/{repo}/pulls/{number}/files?per_page=100"),
        pages(f"repos/{repo}/pulls/{number}/reviews?per_page=100"),
        pages(f"repos/{repo}/actions/workflows/gate.yml/runs?head_sha={head}&per_page=100"),
        team,
        reviewer,
        repo,
    )
    if why is None and left <= 0:
        why = f"今天已经自动合并了 {DAILY_LIMIT} 个"
    if why:
        print(f"#{number}: 留给人（{why}）")
        return False
    # 先贴标签再合并：反过来的话，贴标签失败时当天的计数会少算。没合并成的不计数，标签拿掉。
    api(f"repos/{repo}/issues/{number}/labels", "-X", "POST", "-f", f"labels[]={LABEL}")
    try:
        api(f"repos/{repo}/pulls/{number}/merge", "-X", "PUT", "-f", f"sha={head}", "-f", "merge_method=merge")
    except subprocess.CalledProcessError:
        api(f"repos/{repo}/issues/{number}/labels/{LABEL}", "-X", "DELETE")
        raise
    print(f"#{number}: 已合并")
    return True


def main():
    repo = os.environ["GITHUB_REPOSITORY"]
    team, reviewer = os.environ.get("TEAM_LOGIN", ""), os.environ.get("REVIEWER_LOGIN", "")
    left = DAILY_LIMIT - merged_today(repo)
    failed = False
    for item in pages(f"repos/{repo}/pulls?state=open&base=main&per_page=100"):
        # 一个 PR 出错不挡住后面的，最后整次算失败，让人看到。
        try:
            left -= consider(repo, item["number"], team, reviewer, left)
        except (subprocess.CalledProcessError, KeyError, TypeError) as e:
            failed = True
            print(f"#{item['number']}: 出错（{type(e).__name__}）")
    sys.exit(failed)


if __name__ == "__main__":
    main()
