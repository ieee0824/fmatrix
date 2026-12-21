#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p ../build
ld=${LD_LLD:-$(command -v ld.lld || echo /opt/homebrew/opt/lld@20/bin/ld.lld)}
clang --target=arm-none-eabi -mcpu=arm1176jzf-s -mfpu=vfp -mfloat-abi=hard -O3 -ffp-contract=off -ffreestanding -fno-builtin -fno-strict-aliasing -Wall -Wextra -Werror -c reboot.c -o ../build/reboot.o
"$ld" -T app.ld ../build/reboot.o -o ../build/reboot.elf
llvm-objcopy -O binary ../build/reboot.elf ../build/reboot.bin
