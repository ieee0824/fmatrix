#!/bin/sh
# New cuts for direct ordered products. Requires sh tools/college.sh.
set -eu
cd "$(dirname "$0")/.."
out=${1:-build/merge-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate -ldflags "$link" -o "$out/resbench" ./cmd/resbench
measure() {
 "$out/resbench" -cases "$2" -methods "$3" -seed 20261223 -order "$4" -pairs 8 -target 14ms >"$out/$1.csv"
 python3 tools/single.py "$out/$1.csv" >"$out/$1-summary.csv"
}
for cut in 16384 40000; do
 cases=college-$cut:512x1899x512,college-$cut:1024x1899x1024,college-$cut:2048x1899x2048,college-$cut:4096x1899x4096,college-$cut:1537x1899x773
 measure "temporal-$cut" "$cases" blas,one,rle,changes,changes-first,merged-changes,merged-changes-first,events "$cut"
done
measure types step:128,step:256,step:512,step:1024,step:2048,step:4096,cross:521x877x1151,diagonal:256,diagonal:512,diagonal:1024,walk:512,walk:1024 blas,one,rle,runs,merge 93680
python3 tools/residual_report.py "$out" --suites temporal-16384,temporal-40000,types
