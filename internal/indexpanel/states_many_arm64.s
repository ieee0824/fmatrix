//go:build !armprobe && !purego

#include "textflag.h"

// Two rows per pass, two accumulators per row. Every input field is
// one byte and the last load ends exactly at the end of the second row.
#define FIRST(a,b,r,lo,hi) \
	MOVBU a(R1),R14; MOVBU b(R1),R15; \
	FMOVD (r)(R14<<3),lo; FMOVD (r)(R15<<3),hi
#define NEXT(a,b,r,lo,hi) \
	FIRST(a,b,r,F4,F5); VADD V4.H4,lo.H4,lo.H4; VADD V5.H4,hi.H4,hi.H4
#define FINISH(step) \
	VADD V2.H4,V0.H4,V0.H4; VADD V3.H4,V1.H4,V1.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V1.H4,V1.S4; \
	FSTPQ (F0,F1),0(R0); ADD $32,R0; ADD $step,R1; SUBS $1,R4

TEXT ·gatherManyBytes(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD src+8(FP),R1
	MOVD w+16(FP),R2
	MOVD base+24(FP),R3
	MOVD pairs+32(FP),R4
	MOVD n+40(FP),R5
	MOVD 0(R3),R6
	ADD R6<<3,R2,R6
	MOVD 8(R3),R7
	ADD R7<<3,R2,R7
	MOVD 16(R3),R8
	ADD R8<<3,R2,R8
	MOVD 24(R3),R9
	ADD R9<<3,R2,R9
	CMP $4,R5
	BEQ bytes4
	MOVD 32(R3),R10
	ADD R10<<3,R2,R10
	CMP $5,R5
	BEQ bytes5
	MOVD 40(R3),R11
	ADD R11<<3,R2,R11
	CMP $6,R5
	BEQ bytes6
	MOVD 48(R3),R12
	ADD R12<<3,R2,R12
	CMP $7,R5
	BEQ bytes7
	MOVD 56(R3),R13
	ADD R13<<3,R2,R13
bytes8:
	FIRST(0,8,R6,F0,F1)
	FIRST(1,9,R7,F2,F3)
	NEXT(2,10,R8,V0,V1)
	NEXT(3,11,R9,V2,V3)
	NEXT(4,12,R10,V0,V1)
	NEXT(5,13,R11,V2,V3)
	NEXT(6,14,R12,V0,V1)
	NEXT(7,15,R13,V2,V3)
	FINISH(16)
	BNE bytes8
	RET

bytes7:
	FIRST(0,7,R6,F0,F1)
	FIRST(1,8,R7,F2,F3)
	NEXT(2,9,R8,V0,V1)
	NEXT(3,10,R9,V2,V3)
	NEXT(4,11,R10,V0,V1)
	NEXT(5,12,R11,V2,V3)
	NEXT(6,13,R12,V0,V1)
	FINISH(14)
	BNE bytes7
	RET

bytes6:
	FIRST(0,6,R6,F0,F1)
	FIRST(1,7,R7,F2,F3)
	NEXT(2,8,R8,V0,V1)
	NEXT(3,9,R9,V2,V3)
	NEXT(4,10,R10,V0,V1)
	NEXT(5,11,R11,V2,V3)
	FINISH(12)
	BNE bytes6
	RET

bytes5:
	FIRST(0,5,R6,F0,F1)
	FIRST(1,6,R7,F2,F3)
	NEXT(2,7,R8,V0,V1)
	NEXT(3,8,R9,V2,V3)
	NEXT(4,9,R10,V0,V1)
	FINISH(10)
	BNE bytes5
	RET

bytes4:
	FIRST(0,4,R6,F0,F1)
	FIRST(1,5,R7,F2,F3)
	NEXT(2,6,R8,V0,V1)
	NEXT(3,7,R9,V2,V3)
	FINISH(8)
	BNE bytes4
	RET
