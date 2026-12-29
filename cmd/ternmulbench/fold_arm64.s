//go:build (darwin || linux) && arm64 && !purego

#include "textflag.h"

// This separate sum is the vectorized, still-staged control.
TEXT ·foldAdd(SB),NOSPLIT,$0-24
	MOVD d+0(FP),R0
	MOVD w+8(FP),R1
	MOVD count+16(FP),R2
again:
	VLD1 (R0),[V0.S4,V1.S4,V2.S4,V3.S4]
	VLD1.P 64(R1),[V4.S4,V5.S4,V6.S4,V7.S4]
	VADD V0.S4,V4.S4,V0.S4
	VADD V1.S4,V5.S4,V1.S4
	VADD V2.S4,V6.S4,V2.S4
	VADD V3.S4,V7.S4,V3.S4
	VST1.P [V0.S4,V1.S4,V2.S4,V3.S4],64(R0)
	SUBS $16,R2
	BNE again
	RET
