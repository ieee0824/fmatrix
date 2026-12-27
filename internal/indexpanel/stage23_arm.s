//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && !purego

#include "textflag.h"

// For each byte, require all bits but the low bit to be zero.
// R8 is the highest byte index in this four-word batch. CLZ/8
// selects the byte within a word, in descending column order.
// Check the leading digit of R3 *before* appending another index.
#define WORD23(w,delta,next,loop) \
	CMP $0,w; BEQ next; \
	BIC.S R11,w,R9; BNE bad; \
loop: \
	TST $0xff000000,R3; BNE bad; \
	CLZ w,R9; BIC.S R12>>R9,w; \
	SUB R9>>3,R8,R9; SUB $delta,R9; \
	ORR R3<<8,R9,R3; BNE loop

TEXT ·readReg23ARM(SB),NOSPLIT,$0-16
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R1
	MOVW rows+8(FP),R2
	MOVW $0x01010101,R11
	MOVW $0x80000000,R12
	ADD $128,R1
row:
	MOVW $1,R3
	MOVW $127,R8
batch:
	MOVM.DB.W (R1),[R4,R5,R6,R7]
	ORR R4,R5,R9
	ORR R6,R9
	ORR.S R7,R9
	BEQ empty
	WORD23(R7,0,word6,bits7)
word6:
	WORD23(R6,4,word5,bits6)
word5:
	WORD23(R5,8,word4,bits5)
word4:
	WORD23(R4,12,empty,bits4)
empty:
	SUB.S $16,R8
	BPL batch
	MOVW R3>>16,R9
	CMP $1,R9
	BLO bad
	MOVW.EQ $0,R9
	MOVB.P R3,1(R0)
	MOVW R3>>8,R3
	MOVB.P R3,1(R0)
	MOVB.P R9,1(R0)
	ADD $256,R1
	SUB.S $1,R2
	BNE row
	MOVW $1,R3
	MOVW R3,ret+12(FP)
	RET
bad:
	MOVW $0,R3
	MOVW R3,ret+12(FP)
	RET
