#!/bin/sh
# Re-run independently. Preserve every earlier result.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/fmbench ./cmd/bench
else
 go build -tags accelerate -o build/fmbench ./cmd/bench
fi
build/fmbench -only mul,fixed,packed,blocked,gonum,strassen,accelerate -rounds 12 -ms 4 \
  -shapes 16,32,64,127,128,192,256,384,512,4x256x256,13x512x128 >"$dest/dense.csv" 2>"$dest/dense.log"
build/fmbench -kind gain -shapes 512x512x128,1024x1024x512 \
  -only mul,accelerate,literal,literal-span,scaled,scaled-span,joined,joined-cold,patch \
  -rounds 12 -ms 5 >"$dest/gain.csv" 2>"$dest/gain.log"
go run ./cmd/summarize "$dest/dense.csv" "$dest/gain.csv" >"$dest/summary.csv"
printf 'Wrote %s\n' "$dest"
