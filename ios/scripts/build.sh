#!/bin/sh
# 生成工程并构建（警告视为错误）。输出只留错误和结果。
#   ios/scripts/build.sh [build|test|build-for-testing] [额外的 xcodebuild 参数…]
set -eu
cd "$(dirname "$0")/.."
action=${1:-build}
[ $# -gt 0 ] && shift
xcodegen generate --quiet
dest=${TP_DESTINATION:-platform=iOS Simulator,name=iPhone 17e}
# 界面测试的截图要和规格对得上：状态栏固定在 10:00（模拟器按 UTC 显示，所以写 Z）、满格、满电。
if [ "$action" = test ]; then
    case "$dest" in
        *id=*) udid=${dest##*id=}; udid=${udid%%,*} ;;
        *name=*)
            name=${dest##*name=}; name=${name%%,*}
            udid=$(xcrun simctl list devices available | grep -F "    $name (" | tail -1 | grep -oE '[0-9A-F-]{36}') ;;
        *) udid= ;;
    esac
    if [ -n "$udid" ]; then
        xcrun simctl boot "$udid" 2>/dev/null || true
        xcrun simctl bootstatus "$udid" -b > /dev/null 2>&1 || true
        xcrun simctl status_bar "$udid" override --time 2026-12-01T10:00:00.000Z --dataNetwork wifi --wifiMode active --wifiBars 3 \
            --cellularMode notSupported --batteryState discharging --batteryLevel 100 2>/dev/null || true
    fi
fi
set +e
xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -destination "$dest" \
    -derivedDataPath build/dd "$action" "$@" > build/xcodebuild.log 2>&1
rc=$?
set -e
grep -E "^/.*: (error|warning): |^\*\* |Test (Case|Suite) .*(passed|failed)|✘|error: " build/xcodebuild.log \
    | grep -v "appintentsmetadataprocessor" | sed -E "s|$(pwd)/||" | sort -u | tail -80
exit $rc
