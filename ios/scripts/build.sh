#!/bin/sh
# 生成工程并构建（警告视为错误）。输出只留错误和结果。
#   ios/scripts/build.sh [build|test|build-for-testing] [额外的 xcodebuild 参数…]
set -eu
cd "$(dirname "$0")/.."
action=${1:-build}
[ $# -gt 0 ] && shift
xcodegen generate --quiet
dest=${TP_DESTINATION:-platform=iOS Simulator,name=iPhone 17e}
set +e
xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -destination "$dest" \
    -derivedDataPath build/dd "$action" "$@" > build/xcodebuild.log 2>&1
rc=$?
set -e
grep -E "^/.*: (error|warning): |^\*\* |Test (Case|Suite) .*(passed|failed)|✘|error: " build/xcodebuild.log \
    | grep -v "appintentsmetadataprocessor" | sed -E "s|$(pwd)/||" | sort -u | tail -80
exit $rc
