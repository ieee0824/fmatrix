#!/bin/sh
# A separate seed and one mixed shape. The raw controls use the same
# 4x4 kernel and stripe widths as the compressed streams, plus h128.
set -euC
cd "$(dirname "$0")/.."
[ "$#" -eq 1 ] || { echo 'usage: sh tools/pi-confirm.sh build/verify' >&2; exit 2; }
prefix=$1
case "$prefix" in build/*|results/*) ;; *) exit 2 ;; esac
case "$prefix" in *..*) exit 2 ;; esac
methods=packed,vector4-w16,vector4-w32,vector4-w32h128,adaptive24,vector4-w16-24,vector4-w32-24
series() {
 csv="$prefix-confirm-$1.csv"
 log="$prefix-confirm-$1.log"
 if [ -e "$csv" ] || [ -e "$log" ]; then echo "output already present: $1" >&2; exit 2; fi
 build/fmctl -pmu -kind "$1" -seed "$2" -shapes "$3" -only "$methods" -rounds 6 bench \
   >"$csv" 2>"$log" || { tail -8 "$log" >&2; exit 1; }
 tail -1 "$csv"
}
series random 1801 64,127,255x257x259,2048x128x512,512,768
series spread 1811 512
