#!/bin/sh
# Repeat the missing stable cases and test crossovers and large sizes.
set -eu
cd "$(dirname "$0")/.."
prev=$1
out=$2
test -x "$prev/native"
mkdir "$out"
export GOMAXPROCS=1
cp "$prev/environment.txt" "$out/environment.txt"
measure(){
 "$prev/native" -seed 20261230 -pairs 14 -probe 10ms -target 19ms -cases "$2" -methods "$3" -order "$4" > "$out/$1.csv"
 python3 tools/single.py "$out/$1.csv" > "$out/$1-summary.csv"
}
core=blas,diff,states,ties,modal,states-first,modal-first
measure forced dense:128,walk:256,step:256 blas,diff,states,ties,center,diff-first,states-first,center-first 77312
measure reverse pulse64:4096,pulse8:4096,pulse64:2048,pulse64:1024,pulse32:1024,pulse8:1024,pulse16:512,pulse8:512 "$core" 77332
measure bins bins4-40000:1024x1899x1024,bins8-40000:1024x1899x1024,bins32-40000:512x1899x512,bins32-16384:512x1899x512,bins8-16384:1024x1899x1024 "$core,sets,sets-first,signs" 77352
python3 tools/states_report.py "$out" --suites forced,reverse,bins --seed 20261230 --pairs 14
