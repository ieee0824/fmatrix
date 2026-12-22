#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=$1
study=${2:-lanes}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
go build -tags benchcontrol -o "$out/native" ./cmd/bitbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
python3 tools/entropy_windows.py "$out" --study "$study" --run "$out/native"
