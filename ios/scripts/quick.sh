#!/bin/sh
# PR 上的快检查：编译 App 和全部测试代码（警告即错误），跑单元测试。整套界面测试在 ci.sh，合进 main 以后跑。
#   ios/scripts/quick.sh
# 快在两处：编译结果按内容缓存（Xcode 26 的编译缓存，放在 build/cas，CI 在两次运行之间留着）；模拟器和编译同时开机。
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
xcodegen generate --quiet

udid=${TP_DESTINATION##*id=}
if [ -z "${TP_DESTINATION:-}" ]; then
    udid=$(xcrun simctl list devices available | grep -E '^ +iPhone' | tail -1 | grep -oE '[0-9A-F-]{36}')
fi
xcrun simctl bootstatus "$udid" -b > /dev/null 2>&1 &

run() {
    set +e
    xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -destination "platform=iOS Simulator,id=$udid" \
        -derivedDataPath build/dd COMPILER_INDEX_STORE_ENABLE=NO COMPILATION_CACHE_ENABLE_CACHING=YES \
        COMPILATION_CACHE_CAS_PATH="$PWD/build/cas" DEBUG_INFORMATION_FORMAT=dwarf "$@" > build/xcodebuild.log 2>&1
    rc=$?
    set -e
    grep -E "^/.*: (error|warning): |^\*\* |✘|Test run with|error: " build/xcodebuild.log \
        | grep -v "appintentsmetadataprocessor\|CoreData" | sort -u | tail -60
    [ $rc -eq 0 ] || exit $rc
}
echo "== 编译 $(date -u +%T)"
run build-for-testing
echo "== 单元测试 $(date -u +%T)"
run test-without-building -only-testing:TravelPaperTests -parallel-testing-enabled NO
grep -q "Test run with [1-9]" build/xcodebuild.log || { echo "没有跑到单元测试" >&2; exit 1; }
echo "== 完成 $(date -u +%T)"
