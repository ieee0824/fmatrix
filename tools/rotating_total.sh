#!/bin/sh
# Direct measurement of one dense preparation plus a complete sequence.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/rotating-total-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
test -r build/CollegeMsg.txt.gz || { echo "Run sh tools/college.sh first." >&2; exit 1; }
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/resbench" ./cmd/resbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure(){
 "$out/resbench" -seed 20261227 -pairs 12 -probe 9ms -target 18ms -cases "$2" -methods "$3" -order "$4" -rights "$5" > "$out/$1.csv"
 python3 tools/single.py "$out/$1.csv" > "$out/$1-summary.csv"
}
core=blas,gemv,one,state,one-total,one-total-checked,state-total,state-total-checked
forward=step:2048x2048x1,step:4096x4096x1,walk:4096x4096x1,diagonal:4096x4096x1,mix1:4096x4224x1,college-40000:4096x1899x1
back=college-40000:4096x1899x1,mix1:4096x4224x1,diagonal:4096x4096x1,walk:4096x4096x1,step:4096x4096x1,step:2048x2048x1
measure double "$back" "$core" 77711 2
measure once "$forward" "$core" 77721 1
measure four "$back" "$core" 77731 4
measure three "$forward" "$core" 77741 3
measure eight "$back" "$core" 77751 8
measure local college-40000:1024x1899x3,college-16384:1537x1899x2,college-40000:1537x1899x4,step:1024x1024x3,walk:1024x1024x3,diagonal:1024x1024x3,mix1:1024x1152x3,rows:521x877x4,walk:1537x769x2,diagonal:1024x1024x5 blas,one,state,one-checked,state-checked,one-wide,state-wide 77761 8
python3 tools/rotating_report.py "$out" --suites double,once,four,three,eight,local --seed 20261227
