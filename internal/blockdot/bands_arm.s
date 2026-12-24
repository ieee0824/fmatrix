//go:build arm.6 && !purego

#include "textflag.h"

// Load eight signed values. Pack bottom and top halfwords (PKHBT)
// in the same order as the unpermuted right operand: 02,46,13,57.
#define GATHER8 \
	MOVM.IA.W (R1), [R4-R9,R11,R12]; \
	WORD $0xe19040d4; WORD $0xe19050d5; \
	WORD $0xe19060d6; WORD $0xe19070d7; \
	WORD $0xe19080d8; WORD $0xe19090d9; \
	WORD $0xe190b0db; WORD $0xe190c0dc; \
	WORD $0xe6844816; WORD $0xe688681b; \
	WORD $0xe6858817; WORD $0xe689b81c; \
	MOVM.IA.W [R4,R6,R8,R11], (R2)
#define GATHERSUM \
	GATHER8; \
	WORD $0xe70ee314; WORD $0xe70ee316; \
	WORD $0xe70ee318; WORD $0xe70ee31b

TEXT ·gatherBytes(SB),NOSPLIT|NOFRAME,$0-16
	MOVW x+0(FP), R0
	MOVW indices+4(FP), R1
	MOVW buf+8(FP), R2
	MOVW blocks+12(FP), R3
	ADD R3<<7, R2, R3
gather:
	GATHER8
	GATHER8
	GATHER8
	GATHER8
	GATHER8
	GATHER8
	GATHER8
	GATHER8
	CMP R3, R2
	BNE gather
	RET

TEXT ·gatherSigned(SB),NOSPLIT,$4-20
	MOVW x+0(FP), R0
	MOVW indices+4(FP), R1
	MOVW buf+8(FP), R2
	MOVW blocks+12(FP), R3
	ADD R3<<7, R2, R3
	MOVW R3, limit-4(SP)
	MOVW $0x00010001, R3
	MOVW $0, R14
gatherSum:
	GATHERSUM
	GATHERSUM
	GATHERSUM
	GATHERSUM
	GATHERSUM
	GATHERSUM
	GATHERSUM
	GATHERSUM
	MOVW limit-4(SP), R4
	CMP R4, R2
	BNE gatherSum
	MOVW R14, ret+16(FP)
	RET
