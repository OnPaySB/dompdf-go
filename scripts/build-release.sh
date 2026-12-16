#!/bin/sh
# Release builds: cross-compiles cmd/dompdf for every supported target and
# collects each build with the dompdf assets it needs at runtime.
#
#   VERSION=v0.1.0 ./scripts/build-release.sh [output-dir]
#
# VERSION is the release tag, stamped into the binary (the PDF Producer, the
# user agent and `dompdf --version`); without it, `git describe` names the
# build. Builds use -trimpath and -buildvcs=false, so the binaries depend only
# on the sources and VERSION, not on the commit that holds them.
#
# Targets: linux/amd64, linux/arm64, windows/amd64, darwin/amd64, darwin/arm64.
# Each target COMPILES; the output layout per target is:
#
#   out/<goos>-<goarch>/dompdf[.exe]     the binary
#   out/<goos>-<goarch>/lib/...          the dompdf assets (html.css, fonts)
#
# The binary finds its installation next to the executable (or through
# DOMPDF_GO_ROOT).
set -e

OUT=${1:-dist}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ASSETS="$ROOT/reference/vendor/dompdf/dompdf"
GO=${GO:-go}
VERSION=${VERSION:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}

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
    CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch "$GO" build -trimpath -buildvcs=false \
        -ldflags "-s -w -X github.com/onpaysb/dompdf-go/internal/version.Version=$VERSION" \
        -o "$OUT/$name/$bin" "$ROOT/cmd/dompdf"

    # The runtime assets: the UA stylesheet and the bundled fonts
    mkdir -p "$OUT/$name/lib/res" "$OUT/$name/lib/fonts"
    cp "$ASSETS/lib/res/html.css" "$OUT/$name/lib/res/"
    cp "$ASSETS/lib/fonts/"*.afm "$OUT/$name/lib/fonts/" 2>/dev/null || true
    cp "$ASSETS/lib/fonts/installed-fonts.dist.json" "$OUT/$name/lib/fonts/"
done

echo
echo "Release builds of $VERSION in $OUT/:"
for target in $TARGETS; do
    name="${target%/*}-${target#*/}"
    ls -la "$OUT/$name" | sed -n '1,3p'
done
