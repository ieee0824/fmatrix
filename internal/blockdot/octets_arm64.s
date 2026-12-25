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


#define OCTET_PREFIX
TEXT ·dotZipSplit12(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define TIGHT_PREFIX
TEXT ·dotZipBase8(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#define PAIRED_PREFIX
TEXT ·dotZipPaired8(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef ZIP_12
#undef ZIP_OCTETS

#define COUNTDOWN
TEXT ·dotZipRaw8(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#define WALK_ANCHORS
TEXT ·dotZipWalk8(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef WALK_ANCHORS
#undef COUNTDOWN
#undef PAIRED_PREFIX
#undef TIGHT_PREFIX
#undef OCTET_PREFIX
#undef ZIP_WORDS
#undef ZIP_EIGHT
#define FRAME_ROWS
TEXT ·dotZipFrameFour(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define FRAME_DOUBLE
TEXT ·dotZipFrameEight(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
