#!/bin/sh
# One fixed factor, varying right operands. All timed products are independent.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/rotating-$(date -u +%Y%m%d-%H%M%S)}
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
 "$out/resbench" -seed 20261226 -pairs 12 -probe 7ms -target 16ms -cases "$2" -methods "$3" -order "$4" -rights "$5" > "$out/$1.csv"
 python3 tools/single.py "$out/$1.csv" > "$out/$1-summary.csv"
}
core=blas,one,state,one-checked,state-checked,prepare-one,prepare-state
small=$core,one-wide,state-wide,spmm,blas-call
measure vector step:64x64x1,step:256x256x1,step:512x512x1,step:1024x1024x1,walk:1024x1024x1,diagonal:1024x1024x1,mix1:1024x1152x1,college-40000:1024x1899x1 "$small,gemv" 64111 8
measure narrow step:1024x1024x3,walk:1024x1024x3,diagonal:1024x1024x3,mix1:1024x1152x3,college-40000:1024x1899x3 "$small" 64131 8
measure width diagonal:1024x1024x2,diagonal:1024x1024x4,diagonal:1024x1024x5,diagonal:1024x1024x8,diagonal:1024x1024x16,diagonal:1024x1024x32,diagonal:1024x1024x65 "$core,one-wide,state-wide" 64151 8
measure rect rows:521x877x4,mix1:249x269x3,mix1:513x559x3,walk:1537x769x2,college-16384:1537x1899x17 "$small" 64171 8
measure control sparse:256x256x1,dense:256x256x1,rapid:256x256x1,permuted:256x256x1 "$small,gemv" 64191 8
measure large step:2048x2048x1,step:4096x4096x1,walk:4096x4096x1,diagonal:4096x4096x1,mix1:4096x4224x1,college-40000:4096x1899x1 "$core,gemv,one-wide,state-wide" 64211 8
measure repeat college-40000:4096x1899x1,diagonal:4096x4096x1,step:4096x4096x1,walk:1024x1024x1,step:1024x1024x1,step:256x256x1 "$core,gemv,one-wide,state-wide" 64231 32
python3 tools/rotating_report.py "$out"
