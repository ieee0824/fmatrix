#!/bin/sh
# Independent 1024-square batches. Use both orders of batch size.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/m2-amortize-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o "$out/bench" ./cmd/bench
else
 go build -tags accelerate -o "$out/bench" ./cmd/bench
fi
for seed in 2113 2203; do
 counts='1 4 8 16'
 if [ "$seed" = 2203 ]; then counts='16 8 4 1'; fi
 for count in $counts; do
  base="$out/$seed-$count"
  { date -u; uptime; } >"$base-load.log"
  "$out/bench" -kind diagonal -seed "$seed" -rhs "$count" -span 64 \
    -only accelerate,patch,patch-cold -rounds 24 -ms 8 -shapes 1024 \
    >"$base.csv" 2>"$base.log"
  { date -u; uptime; } >>"$base-load.log"
  wc -l "$base.csv"
 done
done
