#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
out=${1:-build/rows-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1
go build -buildvcs=false -o "$out/rowbench" ./cmd/rowbench
"$out/rowbench" -cases step:137x511x302,step:512,step:1024,step:2048,step:4096,step:8192,step:16384,wide:1024,wide:2048,wide:4096,wide:8192 -order 63072 >"$out/rows.csv"
python3 tools/single.py --base full "$out/rows.csv" >"$out/rows-summary.csv"

# Separate process per output strategy. Measure peak RSS including Go,
# generation, validation, both reductions and the timing harness.
if [ "$(uname -s)" = Darwin ]; then
 echo 'size,mode,maximum_rss_bytes' >"$out/rss.csv"
 for size in 4096 16384; do
  for mode in stream full; do
   /usr/bin/time -l "$out/rowbench" -cases "step:$size" -mode "$mode" -order 5472 -pairs 2 -target 5ms >"$out/rss-$size-$mode.csv" 2>"$out/rss-$size-$mode.log"
   awk -v size="$size" -v mode="$mode" '/maximum resident set size/ {print size "," mode "," $1; ok=1} END {exit !ok}' "$out/rss-$size-$mode.log" >>"$out/rss.csv"
  done
 done
fi
