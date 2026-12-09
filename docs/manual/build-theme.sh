#!/bin/sh
# Assembles the Aldine theme of the manual into build/themes/aldvs-manual-1.0.0.zip:
# the yaml, the fonts (Cardo, SIL OFL 1.1, from google/fonts commit
# 5f99a56415a5d804aa991b1ffe621f7d9b1dc90b) and the mark, all in docs/manual/theme
# and docs/common/artwork. The fonts are checked against fonts/SHA256SUMS.
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
src=docs/manual/theme
stage=build/manual-theme
(cd "$src/fonts" && sha256sum -c --quiet SHA256SUMS)
mkdir -p "$stage/fonts" "$stage/images" build/themes
cp "$src"/*.yaml "$stage/"
cp "$src"/fonts/*.ttf "$src/fonts/OFL-Cardo.txt" "$stage/fonts/"
cp docs/common/artwork/logo.png "$stage/images/logo.png"
go run ./cmd/aldvs theme pack --force -o build/themes "$stage" >/dev/null
