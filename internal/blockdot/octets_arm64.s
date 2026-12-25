//go:build chainbench && !purego

#include "textflag.h"
#include "zip_order_arm64.h"

#define ZIP_PAIRS
#define ZIP_EIGHT
#define ZIP_WORDS
#define ZIP_OCTETS
TEXT ·dotZipIndex16x4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define ZIP_12
TEXT ·dotZipIndex12x4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
