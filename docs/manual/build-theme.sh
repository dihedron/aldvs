#!/bin/sh
# Assembles the Aldine theme of the manual into build/themes/aldvs-manual-1.0.0.zip:
# the yaml of docs/manual/theme, the mark, and the Cardo fonts (SIL OFL), which
# are fetched at a pinned commit and checked, and kept in build/cache. The fonts
# are not in the repository and are not distributed: the PDF carries subsets.
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
commit=5f99a56415a5d804aa991b1ffe621f7d9b1dc90b
base=https://raw.githubusercontent.com/google/fonts/$commit/ofl/cardo
cache=build/cache/cardo
stage=build/manual-theme
mkdir -p "$cache" "$stage/fonts" "$stage/images" build/themes
fetch() { # name sha256
	if [ ! -f "$cache/$1" ]; then
		curl -fsSL --max-time 120 -o "$cache/$1.part" "$base/$1"
		mv "$cache/$1.part" "$cache/$1"
	fi
	echo "$2  $cache/$1" | sha256sum -c --status - || { echo "build-theme: $1 does not match its checksum" >&2; rm -f "$cache/$1"; exit 1; }
}
fetch Cardo-Regular.ttf bcb81f376f1c3892c7026dabf2beafbd1a7ee8ae95d132ee7d4ff7d7c3988261
fetch Cardo-Bold.ttf 6c9383b1471936ee83b08b67bf79f0ed92bee3d5e8363ec3ba21309d5a272e36
fetch Cardo-Italic.ttf 52c51cfde3a827dd9428511c4a968699952b8a917c5f0e97be782cbfa1880f9c
fetch OFL.txt 8e28b778b6e1a7ff9ca72f4dee2d53120aa2856dc1bfd0be44307e365b0e45bb
cp docs/manual/theme/*.yaml "$stage/"
cp "$cache"/*.ttf "$stage/fonts/"
cp "$cache/OFL.txt" "$stage/fonts/OFL-Cardo.txt"
cp docs/common/artwork/logo.png "$stage/images/logo.png"
go run ./cmd/aldvs theme pack --force -o build/themes "$stage" >/dev/null
