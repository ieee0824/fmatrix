#!/bin/sh
# UCI Chess with the same feature coding and group width as the Zero.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest=${1:-build/m2-chess-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$dest"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o build/chess-bench ./cmd/bench
else
 go build -tags accelerate -o build/chess-bench ./cmd/bench
fi
build/chess-bench -kind chess -width 9 -seed 17 -only mul,accelerate,joined,row16,scaled8,scaled8-cold,ternary,signs,signs-cold \
 -rounds 16 -ms 6 -shapes 3196x36x16,3196x36x256 >"$dest/chess.csv" 2>"$dest/chess.log"
go run ./cmd/summarize "$dest/chess.csv" >"$dest/summary.csv"
printf 'Wrote %s\n' "$dest"
