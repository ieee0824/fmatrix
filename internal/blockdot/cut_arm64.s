//go:build chainbench && !purego

#include "textflag.h"

// The dictionary contains only the nonempty sets that occur.
// One sum: up to 256 original signed bytes in each 16-bit lane.
// One reference: widen four products into 32-bit accumulators.
TEXT ·cutMul4(SB),NOSPLIT,$0-72
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD size+16(FP), R2
	MOVD positions+24(FP), R3
	MOVD refs+32(FP), R4
	MOVD headers+40(FP), R5
	MOVD work+48(FP), R6
	MOVD d+56(FP), R7
	MOVD groups+64(FP), R8
#include "cut_table_arm64.h"
apply:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
group:
	MOVWU.P 4(R5), R9
	MOVB R9, R10
	VDUP R10, V5.H8
	UBFX $8, R9, $23, R11
#include "cut_refs_arm64.h"
done:
	TBZ $31, R9, next
	VADD V1.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
next:
	SUBS $1, R8
	BNE group
	RET
