#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
out=${1:-build/rows-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1
go build -buildvcs=false -o "$out/rowbench" ./cmd/rowbench
"$out/rowbench" -cases step:137x511x302,step:512,step:1024,step:2048,step:4096,step:8192,step:16384,wide:1024,wide:2048,wide:4096,wide:8192 -order 63072 >"$out/rows.csv"
python3 tools/single.py --base full "$out/rows.csv" >"$out/rows-summary.csv"

sh tools/row-rss.sh "$out"
