#!/bin/sh
# Independent 1024-square batches. Use both orders of batch size.
# Pass --repeat as argument two for the preselected confirmation order.
set -eu
cd "$(dirname "$0")/.."
case ${2:-} in ''|--repeat) ;; *) echo "usage: sh tools/m2-amortize.sh [new-dir [--repeat]]" >&2; exit 2 ;; esac
mkdir -p build
out=${1:-build/m2-amortize-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 go build -tags accelerate -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' -o "$out/bench" ./cmd/bench
else
 go build -tags accelerate -o "$out/bench" ./cmd/bench
fi
batch() {
 base="$out/$1-$2"
 { date -u; uptime; } >"$base-load.log"
 "$out/bench" -kind diagonal -seed "$1" -rhs "$2" -span 64 \
   -only accelerate,patch,patch-cold -rounds 24 -ms 8 -shapes 1024 \
   >"$base.csv" 2>"$base.log"
 { date -u; uptime; } >>"$base-load.log"
 wc -l "$base.csv"
}
if [ "${2:-}" = --repeat ]; then
 # The three seeds rotate across batch sizes. Retain every trial even
 # if the OS load increases partway through the confirmation.
 for spec in 2203-8 2011-4 2113-16 2011-1 2113-8 2203-4 \
             2113-1 2203-16 2011-8 2203-1 2011-16 2113-4; do
  batch "${spec%-*}" "${spec#*-}"
 done
else
 for count in 1 4 8 16; do batch 2113 "$count"; done
 for count in 16 8 4 1; do batch 2203 "$count"; done
fi
