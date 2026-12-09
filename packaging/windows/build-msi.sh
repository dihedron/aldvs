#!/bin/sh
# Builds the Windows installer of one aldvs archive with nfpm (the fork that
# has the msi packager and its environment support; see NFPM_REF in the
# workflows).
#   build-msi.sh SRC GOARCH VERSION OUTDIR      (from the repository root)
# SRC is the unpacked Windows archive; GOARCH is amd64 or arm64; the installer
# is OUTDIR/aldvs_VERSION_Windows_x86_64.msi or ..._arm64.msi.
set -eu
src=$(cd "$1" && pwd) goarch=$2 version=${3#v} out=$4
case $goarch in
amd64) name=x86_64 ;;
arm64) name=arm64 ;;
*) echo "build-msi.sh: no installer for $goarch" >&2; exit 1 ;;
esac
# an MSI version is numbers only: 0.8.0-rc.1 becomes 0.8.0
numeric=${version%%[-+]*}
mkdir -p "$out"
out=$(cd "$out" && pwd) conf=$PWD/packaging/windows/nfpm.yaml
cd "$src"
MSI_ARCH=$goarch MSI_VERSION=$numeric nfpm package -p msi -f "$conf" -t "$out/aldvs_${version}_Windows_$name.msi"
