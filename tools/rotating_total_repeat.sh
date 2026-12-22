#!/bin/sh
# Sensitivity to a different input seed, timing order and CPU period.
set -eu
cd "$(dirname "$0")/.."
out=$1
dst=$out/repeat
test -x "$out/resbench" && test -r "$out/paired.csv" || exit 1
mkdir "$dst"
cp "$out/environment.txt" "$dst/"
export GOMAXPROCS=1
measure(){
 "$out/resbench" -seed 20261228 -pairs 16 -probe 10ms -target 21ms -cases "$2" -methods "$3" -order "$4" -rights "$5" > "$dst/$1.csv"
 python3 tools/single.py "$dst/$1.csv" > "$dst/$1-summary.csv"
}
core=blas,gemv,one,state,one-total,one-total-checked,state-total,state-total-checked
measure eight step:4096x4096x1 "$core" 86201 8
measure three diagonal:4096x4096x1,college-40000:4096x1899x1,step:2048x2048x1 "$core" 86211 3
measure double step:4096x4096x1,walk:4096x4096x1 "$core" 86221 2
measure once mix1:4096x4224x1 "$core" 86231 1
measure local college-16384:1537x1899x2 blas,one,state,one-checked,state-checked,one-wide,state-wide 86241 8
python3 tools/rotating_report.py "$dst" --suites eight,three,double,once,local --seed 20261228
