#!/bin/sh
# No original SD image, local update credentials or attached devices.
set -eu
cd "$(dirname "$0")/../.."
mkdir -p build
out=$(mktemp -d build/residual-arm.XXXXXX)
ld=${LD_LLD:-$(command -v ld.lld || echo /opt/homebrew/opt/lld@20/bin/ld.lld)}
arm="--target=arm-none-eabi -mcpu=arm1176jzf-s -mfpu=vfp -mfloat-abi=hard"
go run -buildvcs=false ./tools/armcheck/gen >"$out/data.bin"
clang $arm -c tools/armcheck/start.S -o "$out/start.o"
clang $arm -c firmware/cache.S -o "$out/cache.o"
clang $arm -O3 -ffp-contract=off -ffreestanding -fno-builtin -fno-strict-aliasing \
 -Wall -Wextra -Werror -Ifirmware -c tools/armcheck/check.c -o "$out/check.o"
"$ld" -T firmware/link.ld "$out/start.o" "$out/cache.o" "$out/check.o" -o "$out/check.elf"
llvm-objcopy -O binary "$out/check.elf" "$out/check.img"
python3 tools/armcheck/run.py "$out"
