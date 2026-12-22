#!/bin/sh
set -eu
out=$1
export GOMAXPROCS=1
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
