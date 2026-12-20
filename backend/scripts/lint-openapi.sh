#!/bin/sh
set -eu
spec=../docs/contract/openapi.yaml
dir=$(mktemp -d)
trap 'rm -f "$dir/released.json" "$dir/api.ts" "$dir/consumer.ts"; rmdir "$dir"' EXIT

# Check references, structure and examples on the complete document, including stubs.
npx --yes @redocly/cli@2.97.0 lint "$spec" --config .redocly.yaml
go test -count=1 ./test/...

# Spectral accepts real HTTP redirects as successes. A warning fails the build.
go run ./scripts > "$dir/released.json"
npx --yes @stoplight/spectral-cli@6.17.1 lint --ruleset .spectral.yaml --fail-severity warn "$dir/released.json"

# Match the frontend's TypeScript compiler and type-check the generated source.
npx --yes openapi-typescript@7.13.0 "$spec" --default-non-nullable false -o "$dir/api.ts"
cp scripts/contract-consumer.ts "$dir/consumer.ts"
npx --yes --package=typescript@6.0.3 tsc --strict --noEmit --lib es2023 "$dir/api.ts" "$dir/consumer.ts"
