#!/bin/sh
# Builds the release binaries into dist/.
# Usage: scripts/release.sh [version]
set -eu
cd "$(dirname "$0")/.."
version="${1:-$(git describe --tags --always --dirty)}"
rm -rf dist
mkdir dist
for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
	os=${target%/*}
	arch=${target#*/}
	ext=
	[ "$os" = windows ] && ext=.exe
	out="dist/paperlink-$os-$arch$ext"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" -o "$out" .
	echo "$out"
done
