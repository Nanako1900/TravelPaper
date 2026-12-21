#!/bin/sh
# 从 docs/contract/openapi.yaml 生成 App 的接口代码。
#   ios/scripts/generate-api.sh          重新生成到 TravelPaper/API/Generated/
#   ios/scripts/generate-api.sh --check  只检查已提交的生成代码和当前契约一致，不一致时退出码为 1
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
repo=$(cd "$here/.." && pwd)
tools="$here/Tools/APIGen"
out="$here/TravelPaper/API/Generated"
work="$here/build/apigen"

mkdir -p "$work"
swift build --package-path "$tools" -c release --product normalize-openapi >/dev/null
swift build --package-path "$tools" -c release --product swift-openapi-generator >/dev/null
bin=$(swift build --package-path "$tools" -c release --show-bin-path)

"$bin/normalize-openapi" "$repo/docs/contract/openapi.yaml" "$work/openapi.yaml"

target="$out"
if [ "${1:-}" = "--check" ]; then
    target="$work/check"
    rm -rf "$target"
fi
mkdir -p "$target"
"$bin/swift-openapi-generator" generate "$work/openapi.yaml" \
    --config "$here/TravelPaper/API/openapi-generator-config.yaml" \
    --output-directory "$target" 2>"$work/generator.log" || { cat "$work/generator.log" >&2; exit 1; }

# 规范化之后仍有警告，说明契约里出现了新的不支持写法，生成的类型可能缺字段。
if grep -q 'warning: Schema' "$work/generator.log"; then
    grep 'warning: Schema' "$work/generator.log" >&2
    echo "generate-api: generator skipped schemas; extend Tools/APIGen/normalize-openapi" >&2
    exit 1
fi

if [ "${1:-}" = "--check" ]; then
    if diff -r "$out" "$target" >/dev/null; then
        echo "generated API code matches docs/contract/openapi.yaml"
    else
        echo "generated API code is stale: run ios/scripts/generate-api.sh" >&2
        exit 1
    fi
fi
