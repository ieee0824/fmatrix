#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p ../build
(cd .. && go run ./cmd/sdprep key)
ld=${LD_LLD:-$(command -v ld.lld || echo /opt/homebrew/opt/lld@20/bin/ld.lld)}
arm="--target=arm-none-eabi -mcpu=arm1176jzf-s -mfpu=vfp -mfloat-abi=hard"

for f in app monitor; do
 clang $arm -O3 -ffp-contract=off -ffreestanding -fno-builtin -fno-strict-aliasing -Wall -Wextra -Werror -c "$f.c" -o "../build/$f.o"
done
"$ld" -T app.ld ../build/app.o -o ../build/app.elf
llvm-objcopy -O binary ../build/app.elf ../build/app.bin
for f in start cache; do clang $arm -c "$f.S" -o "../build/$f.o"; done
cd ../build
"$ld" -T ../firmware/link.ld start.o cache.o monitor.o -o monitor.elf
llvm-objcopy -O binary monitor.elf fmatrix.img
wc -c fmatrix.img app.bin
(cd .. && go run ./cmd/sdprep)
