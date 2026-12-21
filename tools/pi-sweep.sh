#!/bin/sh
# v25 sweep. Calibrate on a completed random run before generating the
# held-out repeated inputs. Do not change the program on the board.
set -euC
cd "$(dirname "$0")/.."
[ "$#" -eq 1 ] || { echo "usage: sh tools/pi-sweep.sh build/prefix" >&2; exit 2; }
prefix=$1
case "$prefix" in build/*|results/*) ;; *) exit 2 ;; esac
case "$prefix" in *..*) exit 2 ;; esac
for name in ref-before size25 xl25 ref-after; do
 for ext in csv log; do
  if [ -e "$prefix-$name.$ext" ]; then echo "already recorded: $name" >&2; exit 2; fi
 done
done
chosen=$(python3 tools/pick_strip.py --first "$prefix-strips.csv")
[ -n "$chosen" ] || exit 2
methods=stripe,packed,literal-fused,fused,literal-row16,row16,"$chosen"
printf '%s\n' "Selected $chosen from the independent 512 and 768 trials."
sweep() {
 csv="$prefix-$1.csv"
 log="$prefix-$1.log"
 printf '%s %s\n' "$(date -u +%FT%TZ)" "$1"
 build/fmctl -pmu -shapes "$2" -only "$methods" -rounds 6 -seed 271 -vocab 8 -span 64 large \
   >"$csv" 2>"$log" || { tail -8 "$log" >&2; exit 1; }
 tail -1 "$csv"
}
sh tools/pi-extra.sh "$prefix" ref-before
sweep size25 8,16,20,24,28,32,36,40,48,64,96,128,192,256,384,512,768,1024
sweep xl25 2048,4096
sh tools/pi-extra.sh "$prefix" ref-after
python3 tools/large_profile.py --calibration "$prefix-strips.csv" \
  "$prefix-size25.csv" "$prefix-xl25.csv" >/dev/null
python3 tools/controls.py --calibration "$prefix-strips.csv" \
  "$prefix-ref-before.csv" "$prefix-xl25.csv" "$prefix-ref-after.csv"
