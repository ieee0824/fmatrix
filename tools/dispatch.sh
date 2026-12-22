#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
out=${1:-build/dispatch-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
export GOMAXPROCS=1 GOFLAGS="${GOFLAGS:-} -buildvcs=false"
link=
if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ]; then
 link='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'
fi
go build -tags accelerate -ldflags "$link" -o "$out/resbench" ./cmd/resbench
cases=random:256,random:512,dense:512,distinct:512,permuted:512,rapid:512,sparse:512,chess:512x36x512,chess:1024x36x1024,mnist:512x784x512,mnist:1024x784x1024,step:128,step:256,step:384,step:1024,step:4096
"$out/resbench" -cases "$cases" -methods blas,blas-call,select,setup,select-first -seed 20261224 -pairs 10 -probe 6ms -target 15ms -order 42025 >"$out/call.csv"
python3 tools/single.py "$out/call.csv" >"$out/call-summary.csv"
python3 tools/residual_report.py "$out" --seed 20261224 --suites call
cases=step:384,mnist:1024x784x1024,step:128,random:512,random:256
"$out/resbench" -cases "$cases" -methods blas,blas-call,select,setup,select-first -seed 20261224 -pairs 16 -probe 6ms -target 15ms -order 45012 >"$out/retest.csv"
python3 tools/single.py "$out/retest.csv" >"$out/retest-summary.csv"
python3 tools/residual_report.py "$out" --seed 20261224 --suites call,retest
