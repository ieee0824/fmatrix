#!/bin/sh
# Each sample is the elapsed time of a whole batch. A cold batch encodes
# A once, then multiplies it by the same sequence of distinct B matrices
# used by the other two methods. The int32 references are outside timing.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/m2-rhs-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o "$out/bench" ./cmd/bench
else
 go build -tags accelerate -o "$out/bench" ./cmd/bench
fi
for count in 1 4 8; do
 shapes=512,1024,2048
 if [ "$count" = 4 ]; then shapes=2048,1024,512; fi
 { date -u; uptime; } >"$out/$count-load.log"
 "$out/bench" -kind diagonal -seed 2011 -rhs "$count" -span 64 \
   -only accelerate,patch,patch-cold -rounds 24 -ms 8 -shapes "$shapes" \
   >"$out/$count.csv" 2>"$out/$count.log"
 { date -u; uptime; } >>"$out/$count-load.log"
 cat "$out/$count-load.log"
 wc -l "$out/$count.csv"
done
go run ./cmd/summarize "$out/1.csv" "$out/4.csv" "$out/8.csv" >"$out/summary.csv"
