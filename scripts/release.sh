#!/bin/sh
# Builds the release archives and their checksums into dist/.
# Usage: scripts/release.sh [version]
set -eu
cd "$(dirname "$0")/.."
root=$PWD
version="${1:-$(git describe --tags --always --dirty)}"
rm -rf dist
mkdir dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# The licences of Go and of every library linked into any of the binaries.
notices="$stage/THIRD_PARTY_LICENSES.txt"
goroot=$(go env GOROOT)
golicense="$goroot/LICENSE"
[ -f "$golicense" ] || golicense="$goroot/../LICENSE"
{
	echo "paperlink includes the following software."
	printf '\n==== Go standard library and runtime ====\n\n'
	cat "$golicense"
	for os in windows darwin linux; do
		GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' .
	done | sort -u | while read -r module dir; do
		printf '\n==== %s ====\n\n' "$module"
		found=
		for f in "$dir"/LICENSE* "$dir"/COPYING* "$dir"/NOTICE*; do
			[ -f "$f" ] || continue
			cat "$f"
			found=yes
		done
		[ -n "$found" ] || { echo "no licence file in $module" >&2; exit 1; }
	done
} >"$notices"

for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
	os=${target%/*}
	arch=${target#*/}
	label=$os
	[ "$os" = darwin ] && label=macos
	binary=paperlink
	[ "$os" = windows ] && binary=paperlink.exe
	name="paperlink-$version-$label-$arch"
	mkdir "$stage/$name"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" -o "$stage/$name/$binary" .
	cp README.md LICENSE DESIGN.md style-reference.pdf "$notices" "$stage/$name/"
	cp -R docs "$stage/$name/"
	if [ "$os" = windows ]; then
		(cd "$stage" && zip -qr "$root/dist/$name.zip" "$name")
	else
		COPYFILE_DISABLE=1 tar -C "$stage" -czf "dist/$name.tar.gz" "$name"
	fi
done

cd dist
if command -v sha256sum >/dev/null; then
	sha256sum paperlink-* >SHA256SUMS
else
	shasum -a 256 paperlink-* >SHA256SUMS
fi
ls
