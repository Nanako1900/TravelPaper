#!/bin/sh
# 不签名的发布版编译（警告视为错误）：发布版的优化、`#if DEBUG` 之外的代码、给真机的架构，平时的测试都编译不到。
# 只编译 App，不归档、不签名、不能装到手机上。CI 的整套里跑一遍（.github/workflows/ios.yml 的 release）。
#   ios/scripts/release-build.sh [额外的 xcodebuild 参数…]
set -eu
cd "$(dirname "$0")/.."
xcodegen generate --quiet
mkdir -p build
set +e
xcodebuild -project TravelPaper.xcodeproj -scheme TravelPaper -configuration Release \
    -destination "generic/platform=iOS" -derivedDataPath build/dd COMPILER_INDEX_STORE_ENABLE=NO \
    CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO CODE_SIGN_IDENTITY= build "$@" > build/release.log 2>&1
rc=$?
set -e
grep -E "^/.*: (error|warning): |^\*\* |error: " build/release.log | grep -v "appintentsmetadataprocessor" \
    | sed -E "s|$(pwd)/||" | sort -u | tail -80
# 没认出错误的样子（例如工程本身有问题）时，至少把最后几行留在 CI 的输出里。
[ $rc -eq 0 ] || tail -40 build/release.log
exit $rc
