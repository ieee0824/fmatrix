#!/bin/sh
# One-core comparison. Use the same input generator, widths and vocabulary
# as tools/m2.sh. Only the methods in this comparison change.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-row16-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/rows-bench ./cmd/bench
else
 go build -tags accelerate -o build/rows-bench ./cmd/bench
fi
build/rows-bench -kind gain -seed 17 -only mul,accelerate,joined,joined-cold,bounded,row16,row16-cold \
 -rounds 16 -ms 8 -shapes 512x512x128,1024x1024x512,2048x2048x512 >"$dest/row16.csv" 2>"$dest/row16.log"
go run ./cmd/summarize "$dest/row16.csv" >"$dest/summary.csv"
printf 'Wrote %s\n' "$dest"
