#!/bin/sh
# Sequential use of one connected Pi. Does not reset or update the board.
# Usage: sh tools/pi.sh build/trial names-of-runs...
# Example: sh tools/pi.sh build/replica random-steady spread bytes digits
set -euC
cd "$(dirname "$0")/.."
if [ "$#" -lt 2 ]; then
 echo "usage: sh tools/pi.sh <prefix> <run> ..." >&2
 exit 2
fi
prefix=$1
shift
case "$prefix" in
 build/*|results/*) ;;
 *) echo 'choose a local build/ or results/ prefix' >&2; exit 2 ;;
esac
case "$prefix" in *..*) exit 2;; esac

record() {
 csv="$prefix-$name.csv"
 log="$prefix-$name.log"
 if [ -e "$csv" ] || [ -e "$log" ]; then
  echo "output already present: $name" >&2
  exit 2
 fi
 printf '%s %s\n' "$(date -u +%FT%TZ)" "$name"
 build/fmctl "$@" >"$csv" 2>"$log" || { tail -8 "$log" >&2; exit 1; }
 tail -1 "$csv"
}

dense=vfp,stripe,packed,compact32,wide,adaptive
paired=stripe,packed,literal-fused,fused
for name do
 case "$name" in
 random) record -pmu -kind random -shapes 128,256,512,768 -only "$dense" -rounds 6 -seed 91 bench ;;
 random-steady) record -pmu -kind random -shapes 128,256 -only "$dense" -rounds 6 -seed 91 bench ;;
 spread) record -pmu -kind spread -shapes 128,256 -only "$dense" -rounds 6 -seed 109 bench ;;
 bytes) record -pmu -kind bytes -shapes 31x63x19,128,256,512 -only "$dense",dsp -rounds 8 -seed 31 bench ;;
 digits) record -pmu -kind digits -shapes 1797x64x16,1797x64x256 -only "$dense",dsp -rounds 8 bench ;;
 gain) record -pmu -kind gain -shapes 64,129x127x35,256,512,768 -only vfp,stripe,packed,literal-fused,joined,fused,combined -rounds 6 -seed 31 bench ;;
 noisy) record -pmu -kind noisy -shapes 128,256,512 -only vfp,stripe,packed,adaptive,fused,combined,patch -rounds 6 -seed 31 bench ;;
 narrow) record -shapes 16,24,32,40,48,64,96,128,256,512 -rounds 4 -seed 911 -vocab 16 -span 32 -only "$paired" large ;;
 wide) record -shapes 16,24,32,40,48,64,96,128,256,512 -rounds 4 -seed 913 -vocab 4 -span 128 -only "$paired" large ;;
 size) record -shapes 8,16,20,24,28,32,36,40,48,64,96,128,192,256,384,512,768,1024 -only "$paired" -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 xl) record -shapes 2048,4096 -only "$paired" -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 ref-before|ref-after) record -pmu -kind random -shapes 128 -only packed -rounds 6 -seed 91 bench ;;
 *) echo "unknown run: $name" >&2; exit 2 ;;
 esac
done
