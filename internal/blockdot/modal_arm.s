//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// R1 is a signed coefficient. R8 holds columns 0,2 and R9 holds 1,3.
// SMLABB and SMLABT multiply a signed halfword in each register.
#define SCALE4 \
	WORD $0xe1044881; WORD $0xe1055981; WORD $0xe10668c1; WORD $0xe10779c1

// LDR R11,[R0,R11,LSL #2] loads the original four signed bytes.
// SXTAB16 with rotations 0 and 8 adds two bytes to each pair of
// independent signed 16-bit sums. A chunk contains at most 256 rows.
#define COMMON1 \
	MOVHU.P 2(R2), R11; WORD $0xe790b10b; \
	WORD $0xe688807b; WORD $0xe689947b
#define DIRECT1 \
	MOVHU.P 2(R2), R11; MOVB.P 1(R3), R1; WORD $0xe790b10b; \
	WORD $0xe68f807b; WORD $0xe68f947b; SCALE4

TEXT ·modalRows4(SB),NOSPLIT,$24-28
	MOVW dst+4(FP), R8
	MOVW R8, out-4(SP)
	MOVW rows+20(FP), R9
	ADD R9<<4, R8, R9
	MOVW R9, end-8(SP)
	MOVW col+8(FP), R2
	MOVW val+12(FP), R3
	MOVW headers+16(FP), R1
row:
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	MOVW b+0(FP), R0
	MOVW segments+24(FP), R8
	MOVW R8, left-12(SP)
segment:
	MOVW.P 4(R1), R11
	MOVW R1, head-16(SP)
	MOVW R11<<16, R12
	MOVW R12>>16, R12
	CMP $0, R11
	BLT arc
	MOVW R11>>24, R14
	MOVW R11<<8, R1
	MOVW R1->24, R1
	CMP $0, R1
	BEQ direct
	CMP $0, R14
	ADD.EQ $1, R12, R14
	MOVW.EQ $0, R12
common:
	MOVW R12, explicit-20(SP)
chunk:
	CMP $256, R14
	MOVW.LS $0, R11
	SUB.HI $256, R14, R11
	MOVW.HI $256, R14
	MOVW R11, todo-24(SP)
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R14
	BLT tail
four:
	COMMON1
	COMMON1
	COMMON1
	COMMON1
	SUB.S $4, R14
	BGE four
tail:
	ADD.S $4, R14
	BEQ scale
one:
	COMMON1
	SUB.S $1, R14
	BNE one
scale:
	SCALE4
	MOVW todo-24(SP), R14
	CMP $0, R14
	BNE chunk
	MOVW explicit-20(SP), R12
	CMP $0, R12
	BEQ advance
exceptions:
	SUB.S $4, R12
	BLT remaining
blocks:
	DIRECT1
	DIRECT1
	DIRECT1
	DIRECT1
	SUB.S $4, R12
	BGE blocks
remaining:
	ADD.S $4, R12
	BEQ advance
single:
	DIRECT1
	SUB.S $1, R12
	BNE single
advance:
	MOVW head-16(SP), R1
	MOVW left-12(SP), R8
	ADD $262144, R0
	SUB.S $1, R8
	MOVW R8, left-12(SP)
	BNE segment
	MOVW out-4(SP), R8
	MOVM.IA.W [R4-R7], (R8)
	MOVW R8, out-4(SP)
	MOVW end-8(SP), R9
	CMP R8, R9
	BNE row
	RET
direct:
	CMP $0, R14
	BEQ ungrouped
	CMP $0, R12
	BEQ ungrouped
	MOVW R14, R1
	MOVW $128, R14
	B common
ungrouped:
	ADD.S R14<<16, R12, R12
	BNE exceptions
	B advance
arc:
	MOVW R11<<1, R14
	MOVW R14>>17, R14
	CMP $128, R14
	BGE regular
	CMP $65408, R12
	BGE regular
	SUB $128, R14, R1
	MOVW $128, R14
	ADD $1, R12
	B common
regular:
	ADD $1, R14
	ADD R12, R14
	MOVW R14<<16, R14
	MOVW R14>>16, R14
	CMP R12, R14
	MOVW.CC R14, R8
	MOVW.CC R12, R14
	MOVW.CC R8, R12
	SUB R12, R14
	ADD $1, R12
	MOVB.P 1(R3), R1
	B common
