#!/bin/sh
# Compare int8+exponents, including conversion, with single-thread FP32.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-axes-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/axes-bench ./cmd/bench
else
 go build -tags accelerate -o build/axes-bench ./cmd/bench
fi
build/axes-bench -kind axes -seed 167 -only mul,accelerate,scaled8,scaled8-cold -rounds 16 -ms 6 \
  -shapes 16,31x63x19,64,128,256,512,768,1024 >"$dest/axes.csv" 2>"$dest/axes.log"
go run ./cmd/summarize "$dest/axes.csv" >"$dest/summary.csv"
printf 'Wrote %s\n' "$dest"
