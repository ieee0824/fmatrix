#!/bin/sh
# Repeat all two/three-column cases with the original executable.
set -eu
cd "$(dirname "$0")/.."
prev=$1
out=$2
test -x "$prev/native"
mkdir "$out"
export GOMAXPROCS=1
cp "$prev/environment.txt" "$out/environment.txt"
shapes=384x4096x3,4096x4096x3,384x1280x2,8192x4096x3,384x4096x2,1280x4096x3,384x1280x3,4096x1280x3
"$prev/native" -cases "$shapes" -methods prefix,serial,scaled,shift,expand,bytes,blas -rights 4 -order 78195 -seed 20270103 -pairs 20 -probe 14ms -target 22ms >"$out/short.csv"
python3 tools/single.py --base scaled "$out/short.csv" >"$out/short-summary.csv"
python3 tools/bit_report.py "$out" --seed 20270103 --pairs 20 --suites short
