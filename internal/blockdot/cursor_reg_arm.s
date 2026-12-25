//go:build arm.6 && armprobe && !purego

#include "textflag.h"

#define SINGLE_INDEX
#define PACKED_COUNT
TEXT ·cursorRegMul4(SB),NOSPLIT,$4-36
#include "share_kernel_arm.h"
