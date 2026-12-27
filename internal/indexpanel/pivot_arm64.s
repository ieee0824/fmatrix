//go:build !armprobe && !purego

#include "textflag.h"

// Every iteration extends the table by one chosen column. Gather the
// four original bytes, widen and subtract the reference, in both halves.
// The last group starts at 16*B[a] so the subsequent scan is unchanged.
#define DELTA \
	MOVBU.P 1(R2),R8; ADD R8<<2,R1,R8; VLD1R (R8),[V0.S4]; \
	VSXTL V0.B8,V0.H8; VSUB V7.H8,V0.H8,V0.H8

TEXT ·pivotBlock(SB),NOSPLIT,$0-48
	MOVD out+0(FP),R0
	MOVD b+8(FP),R1
	MOVD indices+16(FP),R2
	MOVD width+24(FP),R3
	MOVD anchor+32(FP),R4
	MOVD bias+40(FP),R5
	MOVD R0,R6
	VLD1R (R4),[V7.S4]
	VSXTL V7.B8,V7.H8
	VEOR V6.B16,V6.B16,V6.B16
	CBZ R5,seed
	VSHL $4,V7.H8,V6.H8
seed:
	FMOVD.P F6,8(R0)
	DELTA
	VADD V6.H4,V0.H4,V0.H4
	FMOVD.P F0,8(R0)
	DELTA
	VLD1 (R6),[V1.H8]
	VADD V0.H8,V1.H8,V1.H8
	VST1.P [V1.H8],16(R0)
	SUB $2,R3
	MOVD $4,R4
double:
	DELTA
	MOVD R6,R5
	MOVD R4,R7
repeat:
	VLD1.P 32(R5),[V1.H8,V2.H8]
	VADD V0.H8,V1.H8,V1.H8
	VADD V0.H8,V2.H8,V2.H8
	VST1.P [V1.H8,V2.H8],32(R0)
	SUBS $4,R7
	BNE repeat
	LSL $1,R4,R4
	SUBS $1,R3
	BNE double
	RET
