//go:build arm.6 && !purego

#include "textflag.h"

// One word covers two adjacent slots. R4 is the exclusive upper bound
// and stays zero until the first nonempty group. R6 selects even bytes.
TEXT ·scanSlice(SB),NOSPLIT|NOFRAME,$0-20
	MOVW src+0(FP), R0
	MOVW words+4(FP), R1
	MOVW $0, R2
	MOVW $4096, R3
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0x00ff00ff, R6
scan:
	MOVW.P 4(R0), R7
	CMP $0, R7
	BEQ next
	CMP $0, R4
	MOVW.EQ R2, R3
	ADD $2, R2, R4
	TST R6, R7
	ADD.NE $1, R5
	BIC.S R6, R7, R8
	ADD.NE $1, R5
next:
	ADD $2, R2
	SUB.S $1, R1
	BNE scan
	MOVW R3, first+8(FP)
	MOVW R4, end+12(FP)
	MOVW R5, count+16(FP)
	RET

// Move bytes 0,2 together, and then 1,3. The two weights occupy
// precisely the low half. Slot R3 is written as a 16-byte offset.
TEXT ·emitSlice(SB),NOSPLIT|NOFRAME,$0-16
	MOVW dst+0(FP), R0
	MOVW src+4(FP), R1
	MOVW words+8(FP), R2
	MOVW $0, R3
emit:
	MOVW.P 4(R1), R4
	CMP $0, R4
	ADD.EQ $2, R3
	BEQ next
	MOVW R4>>8, R5
	AND $255, R4, R6
	AND $0xff00, R5, R7
	ORR.S R7, R6
	ORR.NE R3<<20, R6
	MOVW.NE.P R6, 4(R0)
	ADD $1, R3
	AND $255, R5, R6
	MOVW R4>>24, R7
	ORR.S R7<<8, R6
	ORR.NE R3<<20, R6
	MOVW.NE.P R6, 4(R0)
	ADD $1, R3
next:
	SUB.S $1, R2
	BNE emit
	MOVW dst+0(FP), R1
	SUB R1, R0
	MOVW R0>>2, R0
	MOVW R0, ret+12(FP)
	RET
