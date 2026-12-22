#!/bin/sh
# Fetch the public samples and MNIST before running this on macOS.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=$1
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
go build -tags benchcontrol -o "$out/native" ./cmd/partbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
python3 tools/short_windows.py "$out" --study "${2:-short}" --run "$out/native"
