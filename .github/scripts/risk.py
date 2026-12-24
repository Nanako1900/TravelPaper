#!/usr/bin/env python3
"""按改到的文件判断一个 PR 要跑哪些检查、风险多大。只看改了哪些文件、多少行，不看 PR 里怎么说。

  risk.py <基准提交> <提交>

规则写在 docs/process.md「风险分级」；改这里要一起改那里。
"""
import os
import re
import subprocess
import sys

LOW_MAX_LINES = 120

# 文案（copy/*.ts）不算：那是代码，能做任何事，改成纯数据之前都要人看。
LOW = [re.compile(r"^frontend/src/(?:[^/]+/)*[^/]+\.css$")]
# 样式里能从外面取东西的写法。反斜杠能把它们藏起来；@ 开头的指令里有的能加载代码（Tailwind 的 @plugin）。
REACHES_OUT = re.compile(r"url|import|image|src|@|\\", re.IGNORECASE)
HIGH = [
    (re.compile(r"^docs/contract/"), "接口契约"),
    (re.compile(r"^(backend/internal/(feedback/|web/feedback)|backend/scripts/feedback-catalog\.py$|docs/contract/feedback-(modules|phrases)\.json$)"), "反馈、处理令牌或清单"),
    (re.compile(r"^backend/.*migrations/"), "数据迁移"),
    (re.compile(r"^backend/internal/(ledger|identity|oauth|session|account|pkce|changes|config)/"), "账本、登录、改动组或配置"),
    (re.compile(r"^backend/internal/(sharing|publicbook|members|companions|attachments|album)/"), "分享、同行人或照片"),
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
    "ops": re.compile(r"^(ops/backup/|docker-compose\.coolify\.yml$|\.github/workflows/gate\.yml$|backend/.*migrations/)"),
}


def checks(paths):
    """要跑的检查。"""
    return {name: any(rule.search(p) for p in paths) for name, rule in CHECKS.items()}


def classify(files):
    """files: [(路径, 状态, 增加的行数, 删掉的行数, 补丁)]，二进制文件的行数是 None。返回 (等级, 原因)。"""
    if not files:
        return "normal", ["没有改动"]
    reasons = sorted({why for path, *_ in files for rule, why in HIGH if rule.search(path)})
    if reasons:
        return "high", reasons
    outside = [path for path, *_ in files if not any(rule.search(path) for rule in LOW)]
    if outside:
        return "normal", ["不全是网页的样式"]
    if any(status != "M" for _, status, *_ in files):
        return "normal", ["新增或删除了文件"]
    if any(added is None or removed is None for _, _, added, removed, _ in files):
        return "normal", ["有二进制文件"]
    lines = sum(added + removed for _, _, added, removed, _ in files)
    if lines > LOW_MAX_LINES:
        return "normal", [f"改了 {lines} 行，超过 {LOW_MAX_LINES} 行"]
    for path, _, added, _, patch in files:
        # 补丁太大时接口不给，或者给不全：数一数，对不上就不算。
        new = [line[1:] for line in (patch or "").split("\n") if line.startswith("+")]
        if len(new) != added:
            return "normal", ["看不到完整的改动"]
        # 看不见的字符（别的换行符、零宽字符等）没有正当用处，只会骗过检查和人眼。
        if any(not c.isprintable() and c != "\t" for line in new for c in line):
            return "normal", ["样式里有看不见的字符"]
        if any(REACHES_OUT.search(line) for line in new):
            return "normal", ["样式里有可能取外部内容的写法"]
    return "low", ["只改了网页的样式"]


def parse(numstat, name_status):
    status = {}
    for line in filter(None, name_status.split("\n")):
        kind, path = line.split("\t", 1)
        status[path] = kind
    files = []
    for line in filter(None, numstat.split("\n")):
        added, removed, path = line.split("\t", 2)
        number = lambda v: None if v == "-" else int(v)  # noqa: E731
        # git 给名字里有引号、制表符的文件加引号：去掉开头的，目录照样认得；结尾的留着，它就不会算低风险。
        files.append((path.removeprefix('"'), status[path], number(added), number(removed), ""))
    return files


def hunks(patch):
    """去掉补丁的文件头（里面也有 + 开头的行），和 GitHub 接口给的一样从 @@ 开始。"""
    at = patch.find("\n@@")
    return patch[at + 1 :] if at >= 0 else ""


def main():
    def diff(*args):
        cmd = ["git", "-c", "core.quotepath=off", "diff", "--no-renames", *args]
        # 不用 text=True：它会把单独的回车换成换行。
        return subprocess.run(cmd, check=True, capture_output=True).stdout.decode("utf-8", "replace")

    span = sys.argv[1:3]
    files = parse(diff("--numstat", *span), diff("--name-status", *span))
    files = [(*f[:4], hunks(diff("-U0", *span, "--", f[0])) if any(r.search(f[0]) for r in LOW) else "") for f in files]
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
