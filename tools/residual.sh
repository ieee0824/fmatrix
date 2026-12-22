#!/bin/sh
# Confirmatory single-thread trials on the Mac. Run from repository root.
# Keep each directory immutable. No physical board or model required.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/residual-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
export GOMAXPROCS=1
if [ -z "${SDKROOT:-}" ] && [ -d /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk ]; then
 export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk
fi
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
for file in build/kr-vs-kp.data build/t10k-images-idx3-ubyte.gz; do
 test -r "$file" || { echo "Populate build/ via tools/chess.sh and tools/mnist.sh first." >&2; exit 1; }
done
go build -tags accelerate -ldflags "$link" -o "$out/native" ./cmd/resbench
go build -tags purego,accelerate -ldflags "$link" -o "$out/portable" ./cmd/resbench
{
 go version
 go env GOOS GOARCH
 uname -r
 git rev-parse HEAD
} >"$out/environment.txt"
bench() {
 exe=$1 name=$2 order=$3 cases=$4 methods=$5
 echo "[$name]" >&2
 "$out/$exe" -seed 20261223 -order "$order" -cases "$cases" -methods "$methods" \
  -pairs 8 -target 12ms >"$out/$name.csv"
 python3 tools/single.py "$out/$name.csv" >"$out/$name-summary.csv"
}
bench native size 8201 step:32,step:64,step:128,step:192,step:256,step:384,step:512,step:768,step:1024,step:1536,step:2048 \
 blas,one,rle,chain,select,setup,select-first,left-first,rle-first
bench native large 8301 step:3072,step:4096 \
 blas,one,rle,select,setup,select-first
bench native patterns 8401 cross:1024,cross:521x877x1151,step:1537x769x997,walk:512,walk:1024,diagonal:1024 \
 blas,go,patch,one,rle,chain,select,setup,select-first,left-first,rle-first
bench native thin 8501 step:1024x1024x1,rows:2048x2048x1,step:4096x4096x1 \
 blas,gemv,go,one,select,setup,select-first,left-first
bench native left 8601 rows:1024,rows:1024x1024x3,rows:2048x1024x33 \
 blas,go,one,select,setup,select-first,left-first,runs
bench native shuffled 8701 permuted:256,permuted:512,permuted:1024,permuted:2048 \
 blas,sum,sum-left,sum-sweep,sort,select,select-first
bench native controls 8801 random:256,random:512,dense:512,distinct:512,rapid:512,sparse:512 \
 blas,go,patch,spmm,csr,select,setup,select-first
bench native chess 8901 chess:512x36x512,chess:1024x36x1024 \
 blas,go,patch,signs,select,setup,select-first
bench native mnist 9001 mnist:512x784x512,mnist:1024x784x1024 \
 blas,go,pair8,csr8,select,setup,select-first
bench native prior 9101 step:128,step:512,step:1024 \
 blas,go,gonum,blocked,patch,csr,spmm,one,rle,select,select-first
bench portable portable 9201 step:256,step:512,step:1024,cross:1024,walk:1024,rows:1024 \
 blas,one,rle,select,select-first
bench native repeat 9301 walk:1024,cross:1024,step:4096,step:2048,step:1024,step:512,step:256 \
 blas,one,rle,select,setup,select-first
