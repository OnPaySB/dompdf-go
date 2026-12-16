#!/bin/sh
# Release builds: cross-compiles cmd/dompdf for every supported target and
# collects each build with the dompdf assets it needs at runtime.
#
#   ./scripts/build-release.sh [output-dir]
#
# Targets: linux/amd64, linux/arm64, windows/amd64, darwin/amd64, darwin/arm64.
# Each target COMPILES; the output layout per target is:
#
#   out/<goos>-<goarch>/dompdf[.exe]     the binary
#   out/<goos>-<goarch>/lib/...          the dompdf assets (html.css, fonts)
#   out/<goos>-<goarch>/VERSION          the dompdf version
#
# The binary finds its installation next to the executable (or through
# DOMPDF_GO_ROOT).
set -e

OUT=${1:-dist}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ASSETS="$ROOT/reference/vendor/dompdf/dompdf"
GO=${GO:-go}

TARGETS="linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64"

for target in $TARGETS; do
    goos=${target%/*}
    goarch=${target#*/}
    name="$goos-$goarch"
    bin=dompdf
    if [ "$goos" = "windows" ]; then
        bin=dompdf.exe
    fi

    echo "== $name"
    mkdir -p "$OUT/$name"
    CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch "$GO" build -trimpath \
        -ldflags "-s -w" -o "$OUT/$name/$bin" "$ROOT/cmd/dompdf"

    # The runtime assets: the UA stylesheet, the bundled fonts and the version.
    mkdir -p "$OUT/$name/lib/res" "$OUT/$name/lib/fonts"
    cp "$ASSETS/lib/res/html.css" "$OUT/$name/lib/res/"
    cp "$ASSETS/lib/fonts/"*.afm "$OUT/$name/lib/fonts/" 2>/dev/null || true
    cp "$ASSETS/lib/fonts/installed-fonts.dist.json" "$OUT/$name/lib/fonts/"
    cp "$ASSETS/VERSION" "$OUT/$name/"
done

echo
echo "Release builds in $OUT/:"
for target in $TARGETS; do
    name="${target%/*}-${target#*/}"
    ls -la "$OUT/$name" | sed -n '1,3p'
done
