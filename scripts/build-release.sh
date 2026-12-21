#!/bin/sh
# Release builds: cross-compiles cmd/dompdf for every supported platform, with
# the SHA-256 of each build in SHA256SUMS. These are the files of a GitHub
# release; the dompdf assets the binary reads at runtime are in php/dompdf-go/lib.
#
#   VERSION=v0.1.0 ./scripts/build-release.sh [output-dir]
#
# VERSION is the release tag, stamped into the binary (the PDF Producer, the
# user agent and `dompdf --version`); without it, `git describe` names the
# build. Builds use -trimpath and -buildvcs=false, so the binaries depend only
# on the sources and VERSION, not on the commit that holds them.
#
# The output is dompdf-go-<goos>-<goarch>[.exe]. Next, pin the sums in the PHP
# package with scripts/pin-binaries.php.
set -e

OUT=${1:-dist}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
GO=${GO:-go}
VERSION=${VERSION:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}

TARGETS="linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64"

mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
rm -f "$OUT"/dompdf-go-* "$OUT/SHA256SUMS"
cd "$ROOT"

for target in $TARGETS; do
    goos=${target%/*}
    goarch=${target#*/}
    name="dompdf-go-$goos-$goarch"
    if [ "$goos" = "windows" ]; then
        name="$name.exe"
    fi

    echo "== $name"
    CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch "$GO" build -trimpath -buildvcs=false \
        -ldflags "-s -w -X github.com/onpaysb/dompdf-go/internal/version.Version=$VERSION" \
        -o "$OUT/$name" ./cmd/dompdf
done

cd "$OUT"
sha256sum dompdf-go-* > SHA256SUMS

echo
echo "Release builds of $VERSION in $OUT:"
cat SHA256SUMS
