//go:build chainbench && !purego

#include "textflag.h"

#include "zip_order_arm64.h"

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
