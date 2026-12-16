#!/bin/sh
# Builds the web player into a folder: the page (web/), the program compiled
# to WebAssembly and Go's own wasm_exec.js from the same toolchain.
#
#   scripts/build-web.sh [OUT_DIR] [VERSION]
#
# OUT_DIR defaults to dist-web, VERSION to "dev".
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-dist-web}
version=${2:-dev}

rm -rf "$out"
mkdir -p "$out"

if [ -d "$root/web" ]; then
	# The tests of the page stay out of what is published.
	for f in "$root"/web/*; do
		[ "$(basename "$f")" = test ] && continue
		cp -R "$f" "$out/"
	done
fi

(cd "$root" && GOOS=js GOARCH=wasm go build -trimpath \
	-ldflags "-s -w -X main.version=$version" \
	-o "$out/repolapse.wasm" ./cmd/repolapse-web)

goroot=$(go env GOROOT)
if [ -f "$goroot/lib/wasm/wasm_exec.js" ]; then
	cp "$goroot/lib/wasm/wasm_exec.js" "$out/"
else
	cp "$goroot/misc/wasm/wasm_exec.js" "$out/"
fi

printf '%s\n' "$version" >"$out/VERSION"
echo "built $out: $(wc -c <"$out/repolapse.wasm" | tr -d ' ') bytes of wasm, go $(go env GOVERSION)"
