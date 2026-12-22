#!/bin/sh
# 交付前和 CI 里跑的全部检查（ios/README.md「检查」）。在任意目录运行：
#   ios/scripts/ci.sh [给测试那一步的 xcodebuild 参数…]
# 参数用来只跑一部分，例如把界面测试分到两台机器上：
#   ios/scripts/ci.sh -only-testing:TravelPaperTests -only-testing:TravelPaperUITests/EditingUITests
#   ios/scripts/ci.sh -skip-testing:TravelPaperTests -skip-testing:TravelPaperUITests/EditingUITests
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
    # 最新的 iOS 运行时里，优先 iPhone 17e（和规格截图同宽），否则任意一台 iPhone；用 id 指定，避免同名多台。
    udid=$(xcrun simctl list devices available -j | node -e '
        const d = JSON.parse(require("fs").readFileSync(0, "utf8")).devices
        const ver = (r) => (r.match(/iOS-(\d+)-(\d+)/) ?? []).slice(1).map(Number)
        const runtimes = Object.keys(d).filter((r) => r.includes("iOS")).sort((a, b) => {
            const [x, y] = [ver(a), ver(b)]
            return (y[0] ?? 0) - (x[0] ?? 0) || (y[1] ?? 0) - (x[1] ?? 0)
        })
        for (const r of runtimes) {
            const all = d[r]
            const pick = all.find((x) => x.name === "iPhone 17e") ?? all.find((x) => /^iPhone \d+$/.test(x.name)) ?? all.find((x) => x.name.startsWith("iPhone"))
            if (pick) { console.log(pick.udid); process.exit(0) }
        }
        process.exit(1)') || { echo "没有可用的 iPhone 模拟器：在 Xcode › Settings › Components 里装一个 iOS 运行时。" >&2; exit 1; }
    TP_DESTINATION="platform=iOS Simulator,id=$udid"
    xcrun simctl list devices available | grep -F "$udid" || true
fi
export TP_DESTINATION
echo "$TP_DESTINATION"

echo "== 构建 App 和测试（警告即错误）"
scripts/build.sh build-for-testing

echo "== 假后端"
port=${TP_MOCK_PORT:-5318}
log="$root/build/mock.log"
mkdir -p build
node Tools/MockServer/server.mjs --port "$port" --log-requests > "$log" 2>&1 &
mock=$!
trap 'kill $mock 2>/dev/null || true' EXIT INT TERM
i=0
until curl -sf "http://127.0.0.1:$port/__mock/health" > /dev/null; do
    i=$((i + 1))
    if [ $i -gt 60 ]; then echo "假后端没有起来："; cat "$log"; exit 1; fi
    sleep 1
done
# 第一次恢复要把假数据的代码全读一遍：趁测试还没开始先做掉。
curl -sf -X POST "http://127.0.0.1:$port/__mock/reset" > /dev/null

echo "== 单元测试和界面测试"
# 以 TEST_RUNNER_ 开头的变量由 xcodebuild 传给测试进程。
TEST_RUNNER_TP_MOCK_URL="http://127.0.0.1:$port" scripts/build.sh test-without-building "$@"
