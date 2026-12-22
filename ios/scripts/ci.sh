#!/bin/sh
# 交付前和 CI 里跑的全部检查（ios/README.md「检查」）。在任意目录运行：
#   ios/scripts/ci.sh [给测试那一步的 xcodebuild 参数…]
# 参数用来只跑一部分，例如把界面测试分到两台机器上：
#   ios/scripts/ci.sh -only-testing:TravelPaperTests -only-testing:TravelPaperUITests/EditingUITests
#   ios/scripts/ci.sh -skip-testing:TravelPaperTests -skip-testing:TravelPaperUITests/EditingUITests
#   ios/scripts/ci.sh audit 1 2     系统的无障碍检查，分成 2 份跑第 1 份（见最后）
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
# CI 上的模拟器头几分钟在后台建索引，慢到一个空请求要 20 秒：先开机，趁构建的时候缓过来。
# 机器自己的 Spotlight 会给构建产物建索引，占掉大半个核，也用不着，关掉。
if [ -n "${CI:-}" ]; then
    sudo -n mdutil -a -i off > /dev/null 2>&1 || true
    xcrun simctl bootstatus "${TP_DESTINATION##*id=}" -b > /dev/null 2>&1 &
fi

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

if [ -n "${CI:-}" ]; then
    echo "== 等机器空下来（最多 3 分钟）"
    for _ in $(seq 1 18); do
        idle=$(top -l 2 -s 3 -n 0 | awk '/CPU usage/ { v = $7 } END { print int(v) }')
        echo "空闲 $idle%"
        [ "$idle" -lt 60 ] || break
        sleep 7
    done
fi

echo "== 单元测试和界面测试"
# 以 TEST_RUNNER_ 开头的变量由 xcodebuild 传给测试进程。
export TEST_RUNNER_TP_MOCK_URL="http://127.0.0.1:$port"
if [ "${1:-}" != audit ]; then
    scripts/build.sh test-without-building "$@"
    exit
fi

# 系统的无障碍检查偶尔会在某一屏上卡死，之后整个模拟器连普通的查询都超时，把后面的测试一起拖垮。
# 所以一个测试一个测试地跑，中间重启模拟器：卡住的那个照样算失败，不重试，只是不连累别的。
# 测试的名单从源码里数，新加的不用登记。
part=$2 parts=$3
udid=${TP_DESTINATION##*id=}
(while :; do date -u +%T; top -l 2 -s 2 -n 8 -o cpu -stats pid,command,cpu,mem | tail -9; sleep 30; done) > build/top.log 2>&1 &
sampler=$!
trap 'kill $mock $sampler 2>/dev/null || true' EXIT INT TERM
rc=0 n=0 ran=0
tests() { sed -n "/^final class $1/,/^}/s/.*func \(test[A-Za-z]*\)().*/$1\/\1/p" TravelPaperUITests/*.swift; }
for t in $(tests AccessibilityAuditUITests; tests AccessibilityTextUITests); do
    n=$((n + 1))
    [ $((n % parts)) -eq $((part % parts)) ] || continue
    ran=$((ran + 1))
    echo "== $t"
    xcrun simctl shutdown "$udid" 2>/dev/null || true
    scripts/build.sh test-without-building "-only-testing:TravelPaperUITests/$t" || rc=1
    grep -hE "^(AUDIT|TEXT)" build/xcodebuild.log | cut -c1-300 | sort | uniq -c || true
    mv build/xcodebuild.log "build/audit-${t##*/}-${t%%UITests*}.log"
done
[ $ran -gt 0 ] || { echo "没有找到无障碍检查的测试" >&2; exit 1; }
exit $rc
