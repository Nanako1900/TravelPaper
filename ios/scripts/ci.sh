#!/bin/sh
# 交付前和 CI 里跑的全部检查（ios/README.md「检查」）。在任意目录运行：
#   ios/scripts/ci.sh
# 需要：Xcode、xcodegen、Node（并且 frontend/ 已经 npm ci：假后端和文案导出用网页的代码）。
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)

echo "== 生成的接口代码和 openapi.yaml 一致"
scripts/generate-api.sh --check

echo "== 文案和网页 src/copy 一致"
node Tools/Copy/export-copy.mjs --check

echo "== 选模拟器"
if [ -z "${TP_DESTINATION:-}" ]; then
    name=$(xcrun simctl list devices available -j | node -e '
        const d = JSON.parse(require("fs").readFileSync(0, "utf8")).devices
        const all = Object.entries(d).filter(([r]) => r.includes("iOS")).flatMap(([, v]) => v)
        const pick = all.find((x) => x.name === "iPhone 17e") ?? all.find((x) => /^iPhone \d+$/.test(x.name)) ?? all.find((x) => x.name.startsWith("iPhone"))
        if (!pick) process.exit(1)
        console.log(pick.name)')
    TP_DESTINATION="platform=iOS Simulator,name=$name"
fi
export TP_DESTINATION
echo "$TP_DESTINATION"

echo "== 构建（警告即错误）"
scripts/build.sh build

echo "== 假后端"
port=${TP_MOCK_PORT:-5318}
log="$root/build/mock.log"
mkdir -p build
node Tools/MockServer/server.mjs --port "$port" > "$log" 2>&1 &
mock=$!
trap 'kill $mock 2>/dev/null || true' EXIT INT TERM
i=0
until curl -sf "http://127.0.0.1:$port/__mock/health" > /dev/null; do
    i=$((i + 1))
    if [ $i -gt 60 ]; then echo "假后端没有起来："; cat "$log"; exit 1; fi
    sleep 1
done

echo "== 单元测试和界面测试"
# 以 TEST_RUNNER_ 开头的变量由 xcodebuild 传给测试进程。
TEST_RUNNER_TP_MOCK_URL="http://127.0.0.1:$port" scripts/build.sh test
