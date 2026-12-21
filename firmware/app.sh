#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p ../build
ld=${LD_LLD:-$(command -v ld.lld || echo /opt/homebrew/opt/lld@20/bin/ld.lld)}
clang --target=arm-none-eabi -mcpu=arm1176jzf-s -mfpu=vfp -mfloat-abi=hard -O3 -ffp-contract=off -ffreestanding -fno-builtin -fno-strict-aliasing -Wall -Wextra -Werror -c app.c -o ../build/app.o
clang --target=arm-none-eabi -mcpu=arm1176jzf-s -mfpu=vfp -c outer.S -o ../build/outer.o
"$ld" -T app.ld ../build/app.o ../build/outer.o -o ../build/app.elf
llvm-objcopy -O binary ../build/app.elf ../build/app.bin
