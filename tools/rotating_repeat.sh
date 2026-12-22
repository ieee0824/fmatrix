#!/bin/sh
# A separate run with the original binary. Never replace an earlier trial.
set -eu
cd "$(dirname "$0")/.."
out=$1
exe="$out/resbench"
test -x "$exe" && test -r "$out/paired.csv" || exit 1
dst=${2:-"$out/retest"}
mkdir "$dst"
cp "$out/environment.txt" "$dst/"
export GOMAXPROCS=1
measure(){
 "$exe" -seed 20261226 -pairs 16 -probe 10ms -target 18ms -cases "$2" -methods "$3" -order "$4" -rights 8 > "$dst/$1.csv"
 python3 tools/single.py "$dst/$1.csv" > "$dst/$1-summary.csv"
}
core=blas,one,state,one-checked,state-checked,prepare-one,prepare-state
small=$core,one-wide,state-wide,spmm,blas-call
measure width diagonal:1024x1024x5,diagonal:1024x1024x4,diagonal:1024x1024x2 "$core,one-wide,state-wide" 76321
measure narrow college-40000:1024x1899x3,mix1:1024x1152x3,diagonal:1024x1024x3,walk:1024x1024x3,step:1024x1024x3 "$small" 76341
measure vector college-40000:1024x1899x1,mix1:1024x1152x1,diagonal:1024x1024x1,walk:1024x1024x1,step:1024x1024x1,step:512x512x1,step:256x256x1,step:64x64x1 "$small,gemv" 76361
python3 tools/rotating_report.py "$dst" --suites width,narrow,vector
