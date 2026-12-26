//go:build !armprobe && !purego

#include "textflag.h"

// Sums are either four separate halfwords or one linear combination.
// Widths in this experiment are 4..10. Start with the first two entries
// and then add the next input to every entry from the preceding stage.
TEXT ·roundedBlock(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD seed+8(FP),R1
	MOVD delta+16(FP),R2
	MOVD width+24(FP),R3
	MOVD scalar+32(FP),R4
	MOVD R0,R5
	MOVD.P 8(R2),R6
	MOVD.P R1,8(R0)
	SUB $1,R3
	MOVD $2,R7
	CBNZ R4,linear
	FMOVD R1,F0
	FMOVD R6,F1
	VADD V1.H4,V0.H4,V0.H4
	FMOVD.P F0,8(R0)
laneNext:
	MOVD.P 8(R2),R6
	VMOV R6,V1.D2
	MOVD R5,R8
	MOVD R7,R9
laneMore:
	VLD1.P 16(R8),[V0.H8]
	VADD V1.H8,V0.H8,V0.H8
	VST1.P [V0.H8],16(R0)
	SUBS $2,R9
	BNE laneMore
	LSL $1,R7,R7
	SUBS $1,R3
	BNE laneNext
	RET
linear:
	ADD R6,R1,R1
	MOVD.P R1,8(R0)
scalarNext:
	MOVD.P 8(R2),R6
	VMOV R6,V1.D2
	MOVD R5,R8
	MOVD R7,R9
scalarMore:
	VLD1.P 16(R8),[V0.D2]
	VADD V1.D2,V0.D2,V0.D2
	VST1.P [V0.D2],16(R0)
	SUBS $2,R9
	BNE scalarMore
	LSL $1,R7,R7
	SUBS $1,R3
	BNE scalarNext
	RET
