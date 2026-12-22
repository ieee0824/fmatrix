#!/bin/sh
# Compare degree-weighted paths and a persistent state on mixed-density inputs.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/mixed-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate -ldflags "$link" -o "$out/resbench" ./cmd/resbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure() {
 "$out/resbench" -cases "$2" -methods "$3" -seed 20261225 -pairs 10 -target 15ms -probe 6ms -order "$4" >"$out/$1.csv"
 python3 tools/single.py "$out/$1.csv" >"$out/$1-summary.csv"
}
core=blas,weighted,storage,direct,storage-dense,state,state-dense
cold=$core,weighted-first,storage-first,weighted-cert,state-first,state-cert,path-first,path-hybrid-first
measure sparse mix1:512x544x512,mix4:512x544x512,mix16:512x544x512,mix32:512x544x512,mix64:512x544x512,mix256:512x544x512 "$cold" 53281
measure common mix1:1024x1032x1024,mix1:1024x1056x1024,mix1:1024x1152x1024,mix1:1024x1280x1024,mix1:1024x1536x1024 "$cold" 53291
measure shapes mix3:249x269x761,mix8:513x559x179,mix1:2048x2080x2048,mix16:2048x2080x2048 "$cold" 53301
measure paths step:512,step:1024,diagonal:512,diagonal:1024,walk:512,walk:1024,rows:1024,rows:1024x1024x3,rows:2048x2048x1 blas,one,left-first,storage,state,state-dense,state-first,path-first,select,select-first 53311
measure events college-16384:1024x1899x1024,college-40000:1024x1899x1024 blas,one,rle,storage,weighted,state,state-dense,state-first,select,select-first 53321
measure controls random:256,dense:256,rapid:256,sparse:256,permuted:256,chess:512x36x512,mnist:512x784x512 "$core,state-first" 53331
measure repeat mix16:2048x2080x2048,mix1:1024x1280x1024,mix16:512x544x512,mix1:512x544x512,walk:1024,diagonal:1024 blas,storage,weighted,state,state-dense,path-first 53341
python3 tools/residual_report.py "$out" --seed 20261225 --suites sparse,common,shapes,paths,events,controls,repeat
