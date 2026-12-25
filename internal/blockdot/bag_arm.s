//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// The output index and the positions are uint16. Each group encodes
// (rows-1, symbols-1), so both fields may describe 65536. R10 is g.
#define BAG_ZERO \
	MOVW $0, R3; MOVW $0, R4; MOVW $0, R5; MOVW $0, R6

#define BAG_STORE \
	MOVHU.P 2(R14), R8; MOVW dst+4(FP), R9; \
	ADD R8<<4, R9, R9; MOVM.IA [R3-R6], (R9)

#define BAG_HEAD \
	MOVW b+0(FP), R0; MOVW positions+8(FP), R1; MOVW rows+20(FP), R14; \
	MOVW blank+28(FP), R7; CMP $0, R7; BEQ begin; BAG_ZERO; \
blankrows: \
	BAG_STORE; SUB.S $1, R7; BNE blankrows; \
begin: \
	MOVW header+16(FP), R8; MOVW groups+24(FP), R9; \
	CMP $0, R9; BEQ done; MOVW R9, left-8(SP); \
group: \
	MOVW.P 4(R8), R9; MOVW R8, head-4(SP); \
	MOVW R9>>16, R12; ADD $1, R12; MOVHU R9, R7; ADD $1, R7; \
	MOVW R7, size-12(SP); MOVW R2, start-16(SP); B row; \
again: \
	MOVW size-12(SP), R7; MOVW start-16(SP), R2; \
row: \
	BAG_ZERO

#define BAG_TAIL \
	BAG_STORE; SUB.S $1, R12; BNE again; \
	MOVW left-8(SP), R9; MOVW head-4(SP), R8; SUB.S $1, R9; \
	MOVW R9, left-8(SP); BNE group; \
done: \
	RET

// R9 holds the signed coefficient. LDR R8,[R0,R8,LSL #2] then
// SXTB16 of the even and odd bytes. SMLABB/T accumulate four int32s.
#define BAG_TERM \
	MOVHU.P 2(R1), R8; MOVB.P 1(R2), R9; WORD $0xe7908108; \
	WORD $0xe68fb078; WORD $0xe68f8478; \
	WORD $0xe1033b89; WORD $0xe1044889; WORD $0xe1055bc9; WORD $0xe10668c9

TEXT ·bagWords4(SB),NOSPLIT,$16-32
	MOVW values+12(FP), R2
	BAG_HEAD
	SUB.S $4, R7
	BLT tail
four:
	BAG_TERM
	BAG_TERM
	BAG_TERM
	BAG_TERM
	SUB.S $4, R7
	BGE four
tail:
	ADD.S $4, R7
	BEQ save
single:
	BAG_TERM
	SUB.S $1, R7
	BNE single
save:
	BAG_TAIL

// SXTAB16 forms two pairs of int16 partial sums. A symbol describes
// 1..256 positions, giving a tight lower endpoint of -32768.
#define BAG_ADD \
	MOVHU.P 2(R1), R11; WORD $0xe790b10b; WORD $0xe688807b; WORD $0xe689947b

TEXT ·bagRuns4(SB),NOSPLIT,$20-32
	MOVW runs+12(FP), R2
	BAG_HEAD
run:
	MOVW R7, rest-20(SP)
	MOVBU 1(R2), R7
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $3, R7
	BLT tail
four:
	BAG_ADD
	BAG_ADD
	BAG_ADD
	BAG_ADD
	SUB.S $4, R7
	BGE four
tail:
	ADD.S $4, R7
	BEQ scale
single:
	BAG_ADD
	SUB.S $1, R7
	BNE single
scale:
	MOVB.P 2(R2), R11
	MOVW rest-20(SP), R7
	WORD $0xe103388b
	WORD $0xe104498b
	WORD $0xe10558cb
	WORD $0xe10669cb
	SUB.S $1, R7
	BNE run
	BAG_TAIL
