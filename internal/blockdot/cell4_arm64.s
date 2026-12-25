//go:build !purego

#include "textflag.h"
#include "zip_order_arm64.h"

#define ZIP_PAIRS
#define ZIP_EIGHT
#define ZIP_WORDS
TEXT ·dotZipLong4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
