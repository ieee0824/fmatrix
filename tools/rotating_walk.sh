#!/bin/sh
# Retain the one vector condition still short on clean pairs after the repeat.
set -eu
cd "$(dirname "$0")/.."
out=$1
dst=$out/walk
test -x "$out/resbench" && test -r "$out/retest/paired.csv" || exit 1
mkdir "$dst"
cp "$out/environment.txt" "$dst/"
export GOMAXPROCS=1
"$out/resbench" -seed 20261226 -pairs 20 -probe 12ms -target 21ms -cases walk:1024x1024x1 -methods blas,one,state,one-checked,state-checked,prepare-one,prepare-state,one-wide,state-wide,spmm,blas-call,gemv -order 86411 -rights 8 > "$dst/vector.csv"
python3 tools/single.py "$dst/vector.csv" > "$dst/vector-summary.csv"
python3 tools/rotating_report.py "$dst" --suites vector
