#!/bin/sh
# Final TryExact experiment including all dense preparation costs.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/select-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
for file in build/kr-vs-kp.data build/t10k-images-idx3-ubyte.gz build/CollegeMsg.txt.gz; do
 test -r "$file" || { echo 'Populate build/ with tools/chess.sh, tools/mnist.sh and tools/college.sh.' >&2; exit 1; }
done
go build -tags accelerate -ldflags "$link" -o "$out/native" ./cmd/resbench
go build -tags purego,accelerate -ldflags "$link" -o "$out/portable" ./cmd/resbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure(){
 "$out/$1" -seed 20261224 -order "$3" -cases "$4" -methods "blas,select,setup,select-first$5" -pairs 10 -target 15ms -probe 6ms >"$out/$2.csv"
 python3 tools/single.py "$out/$2.csv" >"$out/$2-summary.csv"
}
full=,runs,one,rle,left-first,rle-first
measure native size 41101 step:32,step:64,step:128,step:160,step:192,step:256,step:384,step:448,step:512,step:640,step:768,step:1024,step:1536,step:2048,step:4096 "$full"
measure native patterns 41201 cross:521x877x1151,cross:1024,diagonal:1024,step:1537x769x997,walk:512,walk:1024 "$full"
measure native thin 41301 step:1024x1024x1,step:4096x4096x1,rows:2048x2048x1 ,one,left-first,gemv
measure native left 41401 rows:1024,rows:1024x1024x3,rows:2048x1024x33 ,one,left-first
measure native reject 41501 random:256,random:512,dense:512,distinct:512,permuted:512,rapid:512,sparse:512,chess:512x36x512,chess:1024x36x1024,mnist:512x784x512,mnist:1024x784x1024 ,go
measure native events 41601 college-16384:1024x1899x1024,college-16384:4096x1899x4096,college-40000:1024x1899x1024,college-40000:4096x1899x4096 "$full"
measure portable purego 41701 step:512,step:1024,step:2048,cross:521x877x1151,walk:1024,rows:1024 ,one,left-first
measure native repeat 41801 step:4096,step:2048,step:1024,step:768,step:512,step:448,step:384,step:256,step:160,step:128,walk:1024,cross:521x877x1151 ,one,rle
python3 tools/residual_report.py "$out" --seed 20261224 --suites size,patterns,thin,left,reject,events,purego,repeat
