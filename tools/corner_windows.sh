#!/bin/sh
# Requires macOS Accelerate. Run sh tools/college.sh first.
set -eu
cd "$(dirname "$0")/.."
out=$1
study=${2:-corners}
mkdir -p build
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
    link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate -ldflags "$link" -o "$out/native" ./cmd/cornerbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
python3 tools/corner_windows.py "$out" --study "$study" --run "$out/native"
