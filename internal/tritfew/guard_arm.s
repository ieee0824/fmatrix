//go:build arm.6 && !purego

#include "textflag.h"

// One LDMIA reads two eight-column fields. Multiply the combined
// bit planes by 0x01020408 and use twice the top byte for LDRH.
// R4=0x01010101, R5=0x01020408, R12=510. R10 and LR untouched.
#define BOTH \
	MOVM.IA.W (R0),[R7-R9,R11]; \
	AND R4,R7; AND R4,R8; AND R4,R9; AND R4,R11; \
	ORR R8<<4,R7; ORR R11<<4,R9; \
	MUL R5,R7,R8; MUL R5,R9,R11; \
	AND R8>>23,R12,R8; AND R11>>23,R12,R11; \
	WORD $0xe19180b8; WORD $0xe191b0bb; \
	ADD R8,R6; ADD R11,R6

TEXT ·guardCountARM(SB),NOSPLIT|NOFRAME,$0-16
	MOVW $a+0(FP),R4
	MOVM.IA (R4),[R0-R3]
	MOVW $1,R4
	ORR R4<<8,R4
	ORR R4<<16,R4
	MOVW $8,R5
	ORR R5<<7,R5
	ORR R5<<14,R5
	MOVW $255,R12
	MOVW R12<<1,R12
rows:
	MOVW $0,R6
	BOTH; BOTH; BOTH; BOTH
	BOTH; BOTH; BOTH; BOTH
	MOVH.P R6,2(R2)
	SUB.S $1,R3
	BNE rows
	RET
