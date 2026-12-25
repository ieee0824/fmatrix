//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// func shareMul4(b *int8, dst *int32, size, positions, refs, direct *uint16,
//     headers, work *uint32, d, groups int)
TEXT ·shareMul4(SB),NOSPLIT,$8-40
#include "share_kernel_arm.h"
