#!/usr/bin/env python3
"""按改到的文件判断一个 PR 要跑哪些检查、风险多大。只看路径和行数，不看 PR 里写了什么。

  risk.py <git diff --numstat 的输出> <git diff --name-status 的输出>

规则写在 docs/process.md「风险分级」；改这里要一起改那里。
"""
import os
import re
import sys

LOW_MAX_LINES = 120

LOW = [
    re.compile(r"^frontend/src/copy/(?!.*\.test\.)[^/]+\.ts$"),
    re.compile(r"^frontend/src/(?:[^/]+/)*[^/]+\.css$"),
]
HIGH = [
    (re.compile(r"^docs/contract/"), "接口契约"),
    (re.compile(r"^backend/.*migrations/"), "数据迁移"),
    (re.compile(r"^backend/internal/(ledger|identity|oauth|changes|config)/"), "账本、登录、改动组或配置"),
    (re.compile(r"^frontend/src/features/ledger/engine/"), "网页的账本算法"),
    (re.compile(r"^ios/TravelPaper/(API/Auth|Store)/"), "App 的登录或本机数据"),
    (re.compile(r"^(\.github/|ops/|docker-compose|backend/(Dockerfile|docker-compose))"), "检查、部署或备份"),
    (re.compile(r"^(AGENTS|CLAUDE)\.md$|^docs/process\.md$"), "协作规则"),
]
CHECKS = {
    "frontend": re.compile(r"^(frontend/|\.github/workflows/(frontend|gate)\.yml$)"),
    "backend": re.compile(
        r"^(backend/|frontend/|docs/contract/|docker-compose\.coolify\.yml$|\.github/workflows/(backend|gate)\.yml$)"
    ),
    "ios": re.compile(r"^(ios/|\.github/workflows/ios\.yml$)"),
    "ops": re.compile(r"^(ops/|docker-compose\.coolify\.yml$|\.github/workflows/gate\.yml$|backend/.*migrations/)"),
}


def checks(paths):
    """要跑的检查。"""
    return {name: any(rule.search(p) for p in paths) for name, rule in CHECKS.items()}


def classify(files):
    """files: [(路径, 状态, 增加的行, 删掉的行)]，二进制文件的行数是 None。返回 (等级, 原因)。"""
    if not files:
        return "normal", ["没有改动"]
    reasons = sorted({why for path, *_ in files for rule, why in HIGH if rule.search(path)})
    if reasons:
        return "high", reasons
    outside = [path for path, *_ in files if not any(rule.search(path) for rule in LOW)]
    if outside:
        return "normal", ["不全是网页的文案和样式"]
    if any(status != "M" for _, status, *_ in files):
        return "normal", ["新增或删除了文件"]
    if any(added is None or removed is None for *_, added, removed in files):
        return "normal", ["有二进制文件"]
    lines = sum(added + removed for *_, added, removed in files)
    if lines > LOW_MAX_LINES:
        return "normal", [f"改了 {lines} 行，超过 {LOW_MAX_LINES} 行"]
    return "low", ["只改了网页的文案或样式"]


def parse(numstat, name_status):
    status = {}
    for line in name_status.splitlines():
        kind, path = line.split("\t", 1)
        status[path] = kind
    files = []
    for line in numstat.splitlines():
        added, removed, path = line.split("\t", 2)
        number = lambda v: None if v == "-" else int(v)  # noqa: E731
        # git 给名字里有引号、制表符的文件加引号：去掉开头的，目录照样认得；结尾的留着，它就不会算低风险。
        files.append((path.removeprefix('"'), status[path], number(added), number(removed)))
    return files


def main():
    with open(sys.argv[1], encoding="utf-8") as a, open(sys.argv[2], encoding="utf-8") as b:
        files = parse(a.read(), b.read())
    level, reasons = classify(files)
    out = [f"{name}={'true' if on else 'false'}" for name, on in checks([f[0] for f in files]).items()]
    out.append(f"risk={level}")
    print("\n".join(out))
    if path := os.environ.get("GITHUB_OUTPUT"):
        with open(path, "a", encoding="utf-8") as f:
            f.write("\n".join(out) + "\n")
    if path := os.environ.get("GITHUB_STEP_SUMMARY"):
        name = {"low": "低", "normal": "中", "high": "高"}[level]
        with open(path, "a", encoding="utf-8") as f:
            f.write(f"### 风险：{name}\n\n{'；'.join(reasons)}\n")


if __name__ == "__main__":
    main()
