//go:build !armprobe && !purego

#include "textflag.h"

// Both indices are already byte offsets. Every table has <=32 entries.
TEXT ·usedJoin(SB),NOSPLIT,$0-40
	MOVD dst+0(FP), R0
	MOVD offsets+8(FP), R1
	MOVD a+16(FP), R2
	MOVD b+24(FP), R3
	MOVD n+32(FP), R4
join:
	MOVHU.P 2(R1), R5
	AND $255, R5, R6
	LSR $8, R5
	FMOVD (R2)(R6), F0
	FMOVD (R3)(R5), F1
	VADD V0.H4, V1.H4, V2.H4
	FMOVD.P F2, 8(R0)
	SUBS $1, R4
	BNE join
	RET
