#!/bin/sh
# 生成工程并构建（警告视为错误）。输出只留错误和结果。
#   ios/scripts/build.sh [build|test|build-for-testing|test-without-building] [额外的 xcodebuild 参数…]
set -eu
cd "$(dirname "$0")/.."
action=${1:-build}
[ $# -gt 0 ] && shift
xcodegen generate --quiet
dest=${TP_DESTINATION:-platform=iOS Simulator,name=iPhone 17e}
# 界面测试的截图要和规格对得上：状态栏固定在 10:00（模拟器按 UTC 显示，所以写 Z）、满格、满电。
if [ "$action" = test ] || [ "$action" = test-without-building ]; then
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
        # 图册的界面测试「选十张图上传」要相册里有十张画出来的示例图（scripts/sample-photos.swift，没有人）。
        # 按原文件名数一数，已经放过就不再放（同样的字节放两次，选到的会是重复的）。
        photos_db="$HOME/Library/Developer/CoreSimulator/Devices/$udid/data/Media/PhotoData/Photos.sqlite"
        have=$(sqlite3 "$photos_db" "select count(*) from ZADDITIONALASSETATTRIBUTES where ZORIGINALFILENAME like 'tp-sample-%'" 2>/dev/null || echo 0)
        if [ "${have:-0}" -lt 10 ]; then
            mkdir -p build
            swift scripts/sample-photos.swift build/sample-photos > /dev/null
            xcrun simctl addmedia "$udid" build/sample-photos/*.jpg
        fi
    fi
fi
# 命令行构建用不上 Xcode 的索引：不写它，编译快一些，也少占几百 MB。
set +e
xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -destination "$dest" \
    -derivedDataPath build/dd COMPILER_INDEX_STORE_ENABLE=NO "$action" "$@" > build/xcodebuild.log 2>&1
rc=$?
set -e
grep -E "^/.*: (error|warning): |^\*\* |Test (Case|Suite) .*(passed|failed)|✘|error: " build/xcodebuild.log \
    | grep -v "appintentsmetadataprocessor" | sed -E "s|$(pwd)/||" | sort -u | tail -80
exit $rc
