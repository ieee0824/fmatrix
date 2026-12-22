#!/bin/sh
# Fixed centers versus fully optimized state paths, with dense output.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
out=${1:-build/states-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
test -r build/CollegeMsg.txt.gz || { echo "Run sh tools/college.sh first." >&2; exit 1; }
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate,benchcontrol -ldflags "$link" -o "$out/native" ./cmd/resbench
go build -tags purego,accelerate,benchcontrol -ldflags "$link" -o "$out/pure" ./cmd/resbench
{ go version; go env GOOS GOARCH; uname -r; git rev-parse HEAD; } >"$out/environment.txt"
measure(){
 "$out/$1" -seed 20261229 -pairs 10 -probe 8ms -target 16ms -cases "$3" -methods "$4" -order "$5" > "$out/$2.csv"
 python3 tools/single.py "$out/$2.csv" > "$out/$2-summary.csv"
}
core=blas,diff,states,ties,modal,states-first,modal-first
measure native small pulse1:512,pulse4:512,pulse8:512,pulse16:512,pulse32:512,pulse64:512 "$core,diff-first" 16710
measure native medium pulse64:1024,pulse32:1024,pulse16:1024,pulse8:1024,pulse4:1024,pulse1:1024 "$core,diff-first" 16720
measure native large pulse4:2048,pulse16:2048,pulse32:2048,pulse64:2048,pulse8:4096,pulse32:4096,pulse64:4096 "$core" 16730
measure native shape pulse5:383,pulse13:769,pulse21:1537,diagonal:721x967x1183,diagonal:1024 "$core,diff-first" 16740
measure native prior pulse1:512,pulse8:512,pulse16:512,pulse4:1024,pulse8:1024 "$core,center,raw-left,raw-rle,state-left,diff-first,center-first,ties-first" 16750
measure native controls step:512,step:1024,walk:1024,walk:512,college-16384:1024x1899x1024,college-40000:1024x1899x1024 blas,diff,states,ties,raw-left,raw-rle,state-left,diff-first,states-first,ties-first 16760
measure native forced step:256,walk:256,dense:128,diagonal:256,rapid:256 blas,diff,states,ties,center,diff-first,states-first,center-first 16770
presence=$core,sets,sets-first,signs
measure native early bins1-16384:1024x1899x1024,bins4-16384:1024x1899x1024,bins8-16384:1024x1899x1024,bins16-16384:1024x1899x1024,bins32-16384:512x1899x512,bins64-16384:256x1899x256,bins8-16384:1537x1899x773,bins8-16384:2048x1899x2048 "$presence" 16780
measure native late bins8-40000:2048x1899x2048,bins8-40000:1537x1899x773,bins64-40000:256x1899x256,bins32-40000:512x1899x512,bins16-40000:1024x1899x1024,bins8-40000:1024x1899x1024,bins4-40000:1024x1899x1024,bins1-40000:1024x1899x1024 "$presence" 16790
measure pure portable pulse1:512,pulse8:512,pulse8:1024,pulse16:1024,pulse32:1024,bins8-16384:1024x1899x1024 "$core" 16800
python3 tools/states_report.py "$out"
