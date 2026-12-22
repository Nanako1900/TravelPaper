#!/bin/sh
# 量性能（README「量性能」），CI 不跑。先开着假后端（Tools/MockServer），再：
#   TP_MOCK_URL=http://127.0.0.1:5318 ios/scripts/perf.sh [额外的 xcodebuild 参数…]
# 结果是输出里以 PERF 开头的行，和「measured」那一行（冷启动）。
set -eu
cd "$(dirname "$0")/.."
xcodegen generate --quiet
mkdir -p build
port=${TP_PERF_PORT:-5334}
node Tools/PerfServer/server.mjs --port "$port" --mock "${TP_MOCK_URL:-http://127.0.0.1:5318}" > build/perf-server.log 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true' EXIT INT TERM
i=0
until curl -sf "http://127.0.0.1:$port/__mock/health" > /dev/null; do
    i=$((i + 1))
    if [ $i -gt 60 ]; then echo "没有起来："; cat build/perf-server.log; exit 1; fi
    sleep 1
done
set +e
TEST_RUNNER_TP_PERF_URL="http://127.0.0.1:$port" xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaperPerformance \
    -destination "${TP_DESTINATION:-platform=iOS Simulator,name=iPhone 17e}" -derivedDataPath build/dd test "$@" > build/perf.log 2>&1
rc=$?
grep -E "^PERF |measured \[|^/.*: (error|warning): |Test Case .*(passed|failed)|^\*\* " build/perf.log | sed -E "s|$(pwd)/||"
exit $rc
