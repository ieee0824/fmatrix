#!/bin/sh
# Additional public, structured examples. Run sh tools/college.sh first.
set -eu
cd "$(dirname "$0")/.."
out=${1:-build/events-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate -ldflags "$link" -o "$out/resbench" ./cmd/resbench
for cut in 8192 29917 46000; do
 cases=college-$cut:512x1899x512,college-$cut:1024x1899x1024,college-$cut:2048x1899x2048,college-$cut:4096x1899x4096,college-$cut:1537x1899x773
 "$out/resbench" -cases "$cases" -methods blas,one,rle,select,setup,select-first,changes,changes-first,events \
  -seed 20261223 -order "$cut" -pairs 8 -target 14ms >"$out/temporal-$cut.csv"
 python3 tools/single.py "$out/temporal-$cut.csv" >"$out/temporal-$cut-summary.csv"
done
python3 tools/residual_report.py "$out" --suites temporal-8192,temporal-29917,temporal-46000
