//go:build arm.6 && armprobe && !purego

#include "textflag.h"

#define SINGLE_INDEX
TEXT ·cursorMul4(SB),NOSPLIT,$8-36
#include "share_kernel_arm.h"
