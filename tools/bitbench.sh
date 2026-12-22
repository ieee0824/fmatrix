#!/bin/sh
# Signed 4-bit weights, signed 8-bit right operands; all values exact.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/bitbench-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/native" ./cmd/bitbench
go build -tags purego,accelerate,benchcontrol -ldflags "$link" -o "$out/pure" ./cmd/bitbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure(){
 "$out/$1" -seed 20261231 -pairs 12 -probe 8ms -target 16ms -cases "$3" -methods "$4" -order "$5" -rights "$6" > "$out/$2.csv"
 python3 tools/single.py --base scaled "$out/$2.csv" > "$out/$2-summary.csv"
}
one=prefix,fresh,scaled,shift,expand,bytes,blas,sgemm
many=prefix,serial,scaled,shift,expand,bytes,blas
measure native vector 32x64x1,64x256x1,256x256x1,384x1280x1,384x4096x1,1024x1024x1,4096x1280x1,1280x4096x1,4096x4096x1 "$one" 72315 8
measure native large 32768x4096x1,16384x4096x1,8192x4096x1,4096x8192x1,4096x4096x1,4096x2048x1,4096x1024x1,4096x512x1 "$one" 72335 2
measure native short 384x1280x2,384x1280x3,384x4096x2,384x4096x3,4096x1280x3,1280x4096x3,4096x4096x3,8192x4096x3 "$many" 72355 4
measure native columns 1024x1024x1,1024x1024x2,1024x1024x3,1024x1024x4,1024x1024x5,1024x1024x8,1024x1024x12,1024x1024x16,1024x1024x32,1024x1024x64 "$many" 72375 4
measure native edges 384x1279x1,384x1281x1,384x4095x1,384x4097x1,1032x1027x1,2048x1537x1 "$one" 72395 4
measure pure portable 64x256x1,384x1280x1,384x4096x1,1024x1024x1,384x1280x3,384x4096x3 prefix,scaled,shift,expand,bytes,blas 72415 2
python3 tools/bit_report.py "$out"
