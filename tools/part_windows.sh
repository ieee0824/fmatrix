#!/bin/sh
# Fetch the public samples and MNIST before running this on macOS.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=$1
study=${2:-allocation}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/native" ./cmd/partbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
python3 tools/part_windows.py "$out" --study "$study" --run "$out/native"
