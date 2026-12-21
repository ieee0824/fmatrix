#!/bin/sh
# Additional paired tests for app v19 or newer. Uses the connected Zero
# sequentially. Never flashes an app, resets the board or overwrites a log.
set -euC
cd "$(dirname "$0")/.."
if [ "$#" -lt 2 ]; then
 echo 'usage: sh tools/pi-extra.sh build/trial axes bytes digits pixels ...' >&2
 exit 2
fi
prefix=$1
shift
case "$prefix" in build/*|results/*) ;; *) exit 2 ;; esac
case "$prefix" in *..*) exit 2 ;; esac
record() {
 csv="$prefix-$name.csv"
 log="$prefix-$name.log"
 if [ -e "$csv" ] || [ -e "$log" ]; then echo "output already present: $name" >&2; exit 2; fi
 printf '%s %s\n' "$(date -u +%FT%TZ)" "$name"
 build/fmctl "$@" >"$csv" 2>"$log" || { tail -8 "$log" >&2; exit 1; }
 tail -1 "$csv"
}
profile() { record -pmu -kind "$1" -seed "$2" -shapes "$3" -only "$4" -rounds "$5" bench; }
digits=stripe,packed,dsp,dsp-slab,scaled8,scaled8-slab
panels=stripe,packed,wide,adaptive,adaptive24
bits=stripe,packed,dsp,dsp-slab,ternary,signs
paired=stripe,packed,literal-fused,fused,literal-row16,row16
quad=stripe,packed,adaptive24,scalar4,vector4,scalar4-24,vector4-24
image=packed,scalar4,vector4,affine8-slab,csr8,pair8-full,pair8,pair8-match
for name do
 case "$name" in
 ref-before|ref-after) profile random 91 128 packed 6 ;;
 quad) profile random 91 7x13x5,31x63x19,37x127x273,128,256,512,768 "$quad" 6 ;;
 quad-spread) profile spread 109 256,512 "$quad" 6 ;;
 quad-axes) profile axes 167 256,512,768 packed,scalar4,vector4,scaled8-slab,adaptive24,vector4-24 6 ;;
 quad-mnist) profile mnist 701 1024x784x1024 "$image" 6 ;;
 quad-tail) profile mnist-tail 701 512x784x512 "$image" 6 ;;
 quad-cross) profile mnist-cross 701 1024x784x1024 "$image" 6 ;;
 strips) profile random 91 13x63x29,131x65x277,128,256,512,768 packed,vector4,vector4-w16,vector4-w32,vector4-w64,vector4-w32h16,vector4-w32h128,scalar4-w32 6 ;;
 strips24) profile random 91 128,256,512,768 packed,adaptive24,vector4,vector4-24,vector4-w16-24,vector4-w32-24,vector4-w64-24,vector4-w32h16-24 6 ;;
 strips-spread) profile spread 109 512 packed,adaptive24,vector4,vector4-24,vector4-w16-24,vector4-w32-24,vector4-w64-24,vector4-w32h16-24 6 ;;
 check-pmu) record -pmu -shapes 32,256,1024 -only packed,vector4,row16 -rounds 2 -seed 271 -vocab 8 -span 64 large ;;
 size24) record -pmu -shapes 8,16,20,24,28,32,36,40,48,64,96,128,192,256,384,512,768,1024 -only "$paired",scalar4,vector4 -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 xl24) record -pmu -shapes 2048,4096 -only "$paired",scalar4,vector4 -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 axes) profile axes 167 16,31x63x19,64,128,256,512,768 vfp,stripe,packed,adaptive,scaled8,scaled8-slab 6 ;;
 bytes) profile bytes 31 31x63x19,128,256,512,7x8192x9 "$digits" 8 ;;
 digits) profile digits 31 1797x64x16,1797x64x256 "$digits" 8 ;;
 digits-full) profile digits 31 1797x64x1797 "$digits" 8 ;;
 pixels) profile pixels 31 1797x64x16,1797x64x256 stripe,packed,adaptive,scaled8,scaled8-slab 8 ;;
 random) profile random 91 128,256,512,768 "$panels" 6 ;;
 spread) profile spread 109 128,256,512 "$panels" 6 ;;
 gain) profile gain 31 64,129x127x35,256,512,768 "$paired",combined,row16-combined 6 ;;
 noisy) profile noisy 31 128,256,512 stripe,packed,adaptive,fused,row16,row16-combined,patch 6 ;;
 chess) record -pmu -kind chess -width 9 -span 9 -shapes 3196x36x16,3196x36x256 -only "$bits",row16,row16-combined -rounds 8 bench ;;
 chess-linear) record -pmu -kind chess-linear -seed 43 -width 9 -span 9 -shapes 3196x36x16,3196x36x256 -only "$paired",combined,row16-combined -rounds 8 bench ;;
 binary|mixed|ternary) profile "$name" 127 256x36x256,256x128x256,256x512x256,512,17x8192x8 "$bits" 8 ;;
 size) record -shapes 8,16,20,24,28,32,36,40,48,64,96,128,192,256,384,512,768,1024 -only "$paired" -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 xl) record -shapes 2048,4096 -only "$paired" -rounds 6 -seed 271 -vocab 8 -span 64 large ;;
 *) echo "unknown test $name" >&2; exit 2 ;;
 esac
done
