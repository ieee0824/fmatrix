#!/bin/sh
# Test unpadded vectors with a scalar-tail control, then both operands packed.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/bits-packed-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/native" ./cmd/bitbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure(){
 "$out/native" -seed 20270102 -pairs 16 -probe 12ms -target 20ms -cases "$2" -methods "$3" -order "$4" -rights 4 -right "$5" > "$out/$1.csv"
 python3 tools/single.py --base "$6" "$out/$1.csv" > "$out/$1-summary.csv"
}
measure tail 384x7x1,384x31x1,384x127x1,384x1279x1,384x1280x1,384x1281x1,384x4095x1,384x4096x1,384x4097x1,1032x1027x1,2048x1537x1 prefix,fresh,tail,scaled,bytes 25172 8 tail
measure both 384x1280x1,384x1280x2,384x1280x3,384x1280x4,384x1280x8,384x1280x16,384x4096x1,384x4096x2,384x4096x3,384x4096x4,384x4096x8,384x4096x16,1024x1024x2,1024x1024x3,1024x1024x8,1024x1024x16,4096x4096x2,4096x4096x8 prefix,right8,bytes,blas 25202 4 right8
python3 tools/bit_report.py "$out" --seed 20270102 --pairs 16 --suites tail,both
