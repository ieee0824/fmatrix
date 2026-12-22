#!/bin/sh
# Synthetic exact integer products, with native and dense controls.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=$1
study=${2:-tiles}
case "$study" in
 tiles|tiles-repeat) script=tools/tile_windows.py ;;
 layout|layout-repeat) script=tools/layout_windows.py ;;
 *) echo "unknown study" >&2; exit 2 ;;
esac
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/native" ./cmd/bitbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
python3 "$script" "$out" --study "$study" --run "$out/native"
