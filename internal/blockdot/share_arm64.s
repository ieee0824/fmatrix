//go:build chainbench && !purego

#include "textflag.h"

TEXT ·shareMul4(SB),NOSPLIT,$0-80
#include "share_kernel_arm64.h"
