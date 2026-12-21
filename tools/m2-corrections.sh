#!/bin/sh
# Two independent full-rank samples. Compare reuse with rebuilding the
# dictionary on every multiply. Leave all probes in the output.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/m2-corrections-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o "$out/bench" ./cmd/bench
else
 go build -tags accelerate -o "$out/bench" ./cmd/bench
fi
for seed in 2011 2113; do
 shapes=512,1024,2048
 if [ "$seed" = 2113 ]; then shapes=2048,1024,512; fi
 { date -u; uptime; } >"$out/$seed-load.log"
 "$out/bench" -kind diagonal -seed "$seed" -span 64 -width 32 \
   -only accelerate,scaled-span,joined,patch,patch-cold,patch16-combined \
   -rounds 24 -ms 8 -shapes "$shapes" >"$out/$seed.csv" 2>"$out/$seed.log"
 { date -u; uptime; } >>"$out/$seed-load.log"
 cat "$out/$seed-load.log"
 wc -l "$out/$seed.csv"
done
go run ./cmd/summarize "$out/2011.csv" "$out/2113.csv" >"$out/summary.csv"
