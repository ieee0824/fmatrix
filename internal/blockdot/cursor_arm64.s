//go:build chainbench && !purego

#include "textflag.h"

#define SINGLE_INDEX
TEXT ·cursorMul4(SB),NOSPLIT,$0-72
#include "share_kernel_arm64.h"
