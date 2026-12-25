//go:build chainbench && !purego

#include "textflag.h"

// Dense groups join two even or two odd pairs from consecutive
// 4-coefficient cells. Deposit the left weights in that same order.
DATA ·zipWeightOrder<>+0(SB)/8, $0x0705030106040200
DATA ·zipWeightOrder<>+8(SB)/8, $0x0f0d0b090e0c0a08
GLOBL ·zipWeightOrder<>(SB), RODATA|NOPTR, $16

#define ZIP_PAIRS
#define ZIP_WORDS
TEXT ·dotZipWords4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef ZIP_WORDS

TEXT ·dotZipFour4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define ZIP_EIGHT
TEXT ·dotZipEight4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define ZIP_WORDS
TEXT ·dotZipLong4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
