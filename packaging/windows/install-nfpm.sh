#!/bin/sh
# Builds the nfpm of github.com/dihedron/nfpm, which has the msi packager and
# its environment support (the PATH entry), at a fixed commit, into DIR/nfpm.
#   install-nfpm.sh DIR
set -eu
ref=2849a3bc7975a117ad6d99728cbb44d82311b624 # msi-environment-pr
dir=$1
rm -rf "$dir/nfpm-src"
git clone -q https://github.com/dihedron/nfpm "$dir/nfpm-src"
git -C "$dir/nfpm-src" checkout -q "$ref"
(cd "$dir/nfpm-src" && go build -o "$dir/nfpm" ./cmd/nfpm)
