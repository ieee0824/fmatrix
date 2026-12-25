//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// Load four signed bytes and widen-add into two register pairs.
#define ONES1 \
	MOVHU.P 2(R2), R11; WORD $0xe790b10b; \
	WORD $0xe688807b; WORD $0xe689947b

TEXT ·unitRows4(SB),NOSPLIT,$4-20
	MOVW b+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW col+8(FP), R2
	MOVW sizes+12(FP), R3
	MOVW m+16(FP), R8
	ADD R8<<4, R1, R8
	MOVW R8, end-4(SP)
row:
	MOVW.P 4(R3), R14
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	CMP $0, R14
	BEQ write
chunk:
	CMP $256, R14
	MOVW.LS R14, R12
	MOVW.HI $256, R12
	SUB R12, R14
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R12
	BLT tail
four:
	ONES1
	ONES1
	ONES1
	ONES1
	SUB.S $4, R12
	BGE four
tail:
	ADD.S $4, R12
	BEQ finish
one:
	ONES1
	SUB.S $1, R12
	BNE one
finish:
	ADD R8->16, R6
	ADD R9->16, R7
	MOVW R8<<16, R8
	MOVW R9<<16, R9
	ADD R8->16, R4
	ADD R9->16, R5
	CMP $0, R14
	BNE chunk
write:
	MOVM.IA.W [R4-R7], (R1)
	MOVW end-4(SP), R8
	CMP R8, R1
	BNE row
	RET
