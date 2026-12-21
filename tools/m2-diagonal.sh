#!/bin/sh
# Same seed and matrix layout as the Pi trials. Keep both encodings and
# re-use of immutable encoded operands in the comparison.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-diagonal-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/diagonal-bench ./cmd/bench
else
 go build -tags accelerate -o build/diagonal-bench ./cmd/bench
fi
if [ "${REVERSE:-0}" = 1 ]; then
 shapes=1024,768,512,255x257x259,128
else
 shapes=128,255x257x259,512,768,1024
fi
{ date -u; uptime; } >"$dest/load.log"
build/diagonal-bench -kind diagonal -seed 2011 -width 32 -span 64 \
 -only mul,gonum,accelerate,scaled8,scaled8-cold,row16,row16-cold,patch,patch-cold,patch16-combined,patch16-combined-cold \
 -rounds 12 -ms 5 -shapes "$shapes" >"$dest/diagonal.csv" 2>"$dest/diagonal.log"
{ date -u; uptime; } >>"$dest/load.log"
go run ./cmd/summarize "$dest/diagonal.csv" >"$dest/summary.csv"
cat "$dest/load.log"
wc -l "$dest/diagonal.csv"
