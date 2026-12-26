#!/bin/sh
# Prints docs/styles/sample.md in every style, and a picture of the text page of
# each, for the README. Needs ImageMagick with Ghostscript.
# Usage: scripts/samples.sh
set -eu
cd "$(dirname "$0")/.."
root=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/vault" "$work/out"
printf 'output: ../out\n' >"$work/vault/paperlink.yaml"
styles="book margin manual journal swiss typewriter quiet zine"
for style in $styles; do
	sed "s/^print: page\$/print: page\\
style: $style/" docs/styles/sample.md >"$work/vault/$style.md"
done
go build -o "$work/paperlink" .
"$work/paperlink" "$work/vault" "$work/vault"
for style in $styles; do
	cp "$work/out/$style.pdf" docs/styles/
	magick -density 100 "docs/styles/$style.pdf[1]" -background white -alpha remove \
		-resize 500x -bordercolor '#999999' -border 1 -strip "$root/docs/styles/$style.png"
done
