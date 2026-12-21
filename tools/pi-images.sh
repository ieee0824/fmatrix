#!/bin/sh
# Firmware v23+. Requires build/fmctl and the connected board, no firmware
# changes. Use a new prefix. For MNIST, first run sh tools/mnist.sh.
set -euC
cd "$(dirname "$0")/.."
if [ "$#" -lt 2 ]; then
 echo 'usage: sh tools/pi-images.sh build/images mnist cross tiles density' >&2
 exit 2
fi
prefix=$1
shift
case "$prefix" in build/*|results/*) ;; *) exit 2 ;; esac
case "$prefix" in *..*) exit 2 ;; esac
record() {
 csv="$prefix-$1.csv"
 log="$prefix-$1.log"
 if [ -e "$csv" ] || [ -e "$log" ]; then echo "output already present: $1" >&2; exit 2; fi
 printf '%s %s\n' "$(date -u +%FT%TZ)" "$1"
 build/fmctl -seed 701 -pmu -kind "$2" -shapes "$3" -only "$4" -rounds 6 bench >"$csv" 2>"$log" || { tail -8 "$log" >&2; exit 1; }
 tail -1 "$csv"
}
main=stripe,packed,adaptive24,affine8-slab,csr8,tile8,tile8-128,pair8
tiles=packed,tile8-16,tile8,tile8-64,tile8-128,tile8-separate,pair8-full,pair8
for name do
 case "$name" in
 image-before|image-after) record "$name" random 128 packed ;;
 mnist) record mnist mnist 33x784x19,256x784x256,1024x784x256,1024x784x1024 "$main" ;;
 cross) record cross mnist-cross 256x784x256,1024x784x1024 "$main" ;;
 tiles) record tiles mnist 512x784x512,1024x784x1024 "$tiles" ;;
 tiles-cross) record tiles-cross mnist-cross 512x784x512,1024x784x1024 "$tiles" ;;
 digits) record digits digits 1797x64x256 stripe,packed,dsp-slab,affine8-slab,csr8,tile8,tile8-128,pair8 ;;
 offsets) record offsets mnist-cross 128x784x128,512x784x512 stripe,packed,affine8,affine8-slab ;;
 density) for p in 1 5 15 25 40 55 75 100; do
  record "u8-$p" "u8-$p" 256 stripe,packed,affine8-slab,csr8,tile8,tile8-64,tile8-128,pair8
 done ;;
 *) echo "unknown test $name" >&2; exit 2 ;;
 esac
done
