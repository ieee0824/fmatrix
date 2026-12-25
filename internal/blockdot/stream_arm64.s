//go:build !purego

#include "textflag.h"

#include "dot_macros_arm64.h"
#include "dot_indexed_arm64.h"

// Read a group of four exceptions once. Use the vector shift and
// independently compute table offsets from copies in GPRs.
#define FROM_VECTOR
#define VECTOR_WORDS

// As in the ARMv6 stream, the last dense range has a multiple of
// eight slots, every earlier range one less. Each segment spans at
// most 4096 slots, now 32 KiB of B. All streams advance monotonically.
TEXT ·dotStream4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
