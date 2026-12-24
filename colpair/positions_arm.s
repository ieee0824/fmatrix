//go:build arm.6 && !purego

#include "textflag.h"

// Skip a zero word with one conditional branch. Store the index
// in the corresponding byte lane only for nonzero weights.
TEXT ·indexWords(SB),NOSPLIT|NOFRAME,$0-20
	MOVW dst+0(FP), R0
	MOVW src+4(FP), R1
	MOVW end+8(FP), R2
	MOVW base+12(FP), R3
next:
	MOVW.P 4(R1), R4
	CMP $0, R4
	BEQ skip
	TST $255, R4
	MOVW.NE.P R3, 4(R0)
	ADD $1, R3, R5
	TST $0xff00, R4
	MOVW.NE.P R5, 4(R0)
	ADD $2, R3, R5
	TST $0xff0000, R4
	MOVW.NE.P R5, 4(R0)
	ADD $3, R3, R5
	TST $0xff000000, R4
	MOVW.NE.P R5, 4(R0)
skip:
	ADD $4, R3
	CMP R2, R3
	BLT next
	MOVW dst+0(FP), R1
	SUB R1, R0
	MOVW R0>>2, R0
	MOVW R0, ret+16(FP)
	RET
