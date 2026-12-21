#!/bin/sh
# Compare image Grams and disjoint operands. First run sh tools/mnist.sh.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-mnist-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/image-bench ./cmd/bench
else
 go build -tags accelerate -o build/image-bench ./cmd/bench
fi
if [ "${REVERSE:-0}" = 1 ]; then
 set -- mnist-cross mnist
else
 set -- mnist mnist-cross
fi
methods=mul,accelerate,affine8,affine8-cold,csr8,csr8-cold,tile8-16,tile8,tile8-cold,tile8-64,tile8-128,tile8-separate
if [ "${PAIRS:-0}" = 1 ]; then
 methods=mul,accelerate,affine8,csr8,tile8,tile8-64,tile8-128,pair8-full,pair8,pair8-cold,pair8-match,pair8-match-cold
fi
for name do
 build/image-bench -kind "$name" -seed 71 -only "$methods" \
  -rounds 12 -ms 5 -shapes 256x784x256,1024x784x256,1024x784x1024 >"$dest/$name.csv" 2>"$dest/$name.log"
done
go run ./cmd/summarize "$dest/mnist.csv" "$dest/mnist-cross.csv" >"$dest/summary.csv"
printf 'Wrote %s\n' "$dest"
