//go:build arm.6 && !purego

#include "textflag.h"

// A full unaligned word is assembled only from the four addressable
// bytes. A tail never loads a byte beyond its declared length.
#define BYTE_WORD(src,w,t) \
	MOVBU (src), w; \
	MOVBU 1(src), t; \
	ORR t<<8, w; \
	MOVBU 2(src), t; \
	ORR t<<16, w; \
	MOVBU 3(src), t; \
	ORR t<<24, w; \
	ADD $4, src

#define LAST(src,w,t,n) \
	MOVBU (src), w; \
	CMP $2, n; \
	MOVBU.GE 1(src), t; \
	ORR.GE t<<8, w; \
	MOVBU.GT 2(src), t; \
	ORR.GT t<<16, w

// One word covers two adjacent slots. R4 is the exclusive upper bound
// and stays zero until the first nonempty group. R6 selects even bytes.
#define SCAN(next) \
	CMP $0, R7; \
	BEQ next; \
	CMP $0, R4; \
	MOVW.EQ R2, R3; \
	ADD $2, R2, R4; \
	TST R6, R7; \
	ADD.NE $1, R5; \
	BIC.S R6, R7, R8; \
	ADD.NE $1, R5

TEXT ·scanSlice(SB),NOSPLIT|NOFRAME,$0-20
	MOVW src+0(FP), R0
	MOVW length+4(FP), R1
	MOVW $0, R2
	MOVW $4096, R3
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0x00ff00ff, R6
	SUB.S $4, R1
	BLT partial
	TST $3, R0
	BNE bytes
aligned:
	MOVW.P 4(R0), R7
	SCAN(next)
next:
	ADD $2, R2
	SUB.S $4, R1
	BGE aligned
	B partial
bytes:
	BYTE_WORD(R0,R7,R8)
	SCAN(advance)
advance:
	ADD $2, R2
	SUB.S $4, R1
	BGE bytes
partial:
	ADD.S $4, R1
	BEQ done
	LAST(R0,R7,R8,R1)
	SCAN(done)
done:
	MOVW R3, first+8(FP)
	MOVW R4, end+12(FP)
	MOVW R5, count+16(FP)
	RET

// Move bytes 0,2 together, and then 1,3. The two weights occupy
// precisely the low half. Slot R3 is written as a 16-byte offset.
#define EMIT(next) \
	CMP $0, R4; \
	ADD.EQ $2, R3; \
	BEQ next; \
	MOVW R4>>8, R5; \
	AND $255, R4, R6; \
	AND $0xff00, R5, R7; \
	ORR.S R7, R6; \
	ORR.NE R3<<20, R6; \
	MOVW.NE.P R6, 4(R0); \
	ADD $1, R3; \
	AND $255, R5, R6; \
	MOVW R4>>24, R7; \
	ORR.S R7<<8, R6; \
	ORR.NE R3<<20, R6; \
	MOVW.NE.P R6, 4(R0); \
	ADD $1, R3

TEXT ·emitSlice(SB),NOSPLIT|NOFRAME,$0-16
	MOVW dst+0(FP), R0
	MOVW src+4(FP), R1
	MOVW length+8(FP), R2
	MOVW $0, R3
	SUB.S $4, R2
	BLT partial
	TST $3, R1
	BNE bytes
aligned:
	MOVW.P 4(R1), R4
	EMIT(next)
next:
	SUB.S $4, R2
	BGE aligned
	B partial
bytes:
	BYTE_WORD(R1,R4,R5)
	EMIT(advance)
advance:
	SUB.S $4, R2
	BGE bytes
partial:
	ADD.S $4, R2
	BEQ done
	LAST(R1,R4,R5,R2)
	EMIT(done)
done:
	MOVW dst+0(FP), R1
	SUB R1, R0
	MOVW R0>>2, R0
	MOVW R0, ret+12(FP)
	RET
