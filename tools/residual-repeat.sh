#!/bin/sh
# Additional measurements for comparisons having too few unaffected
# pairs. Keep the original runs in the report.
set -eu
cd "$(dirname "$0")/.."
main=${1:?pass the directory made by tools/residual.sh}
out=$main/retest
mkdir "$out"
export GOMAXPROCS=1
retest() {
 name=$1 exe=$2 order=$3 cases=$4 methods=$5
 echo "[$name]" >&2
 "$main/$exe" -seed 20261223 -order "$order" -pairs 14 -target 25ms -cases "$cases" \
   -methods "$methods" >"$out/$name.csv"
 python3 tools/single.py "$out/$name.csv" >"$out/$name-summary.csv"
}
retest small native 18201 step:192 blas,select,select-first,one
retest left native 18601 rows:1024x1024x3 blas,select,select-first,one
retest controls native 18801 distinct:512 blas,select,select-first,csr
retest chess native 18901 chess:1024x36x1024 blas,select,select-first
retest prior native 19101 step:1024 blas,select,select-first,blocked
retest portable portable 19201 step:512 blas,select,select-first,one
python3 tools/residual_report.py "$out" --suites small,left,controls,chess,prior,portable
