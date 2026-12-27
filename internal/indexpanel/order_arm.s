//go:build arm.6 && armprobe && orderprobe && !purego

#include "textflag.h"

// Keep the first word for two unsigned comparisons. ARM register
// shifts by 32 yield zero (the case with four values below 64).
#define PAIR11 \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define SINGLE11 \
	WORD $0xe7915005; WORD $0xe6888075; WORD $0xe6899475

TEXT ·orderRows(SB),NOSPLIT,$4-28
	MOVW dst+0(FP), R0
	MOVW b+4(FP), R1
	MOVW codes+8(FP), R2
	MOVW table+12(FP), R3
	MOVW $0, R14
	MOVW $0x3ff8, R11
	MOVW $0x1ff8, R12
row:
	MOVW.P 4(R2), R4
	AND R4<<3, R12, R5
	WORD $0xe18380d5 // LDRD R8,R9,[R3,R5]
	AND R4>>7, R12, R5
	PAIR11
	AND R4>>18, R11, R5
	PAIR11
	MOVW R4, first-4(SP)
	MOVW.P 4(R2), R4
	AND R4<<3, R12, R5
	PAIR11
	AND R4>>7, R11, R5
	PAIR11
	AND R4>>18, R11, R5
	PAIR11
	MOVW first-4(SP), R5
	AND $0x100000, R5, R7
	MOVW R7>>15, R7
	CMP R4,R5
	ADD.HI $16,R7
	AND R5<<3,R12,R5
	AND R4<<3,R12,R4
	CMP R4,R5
	ADD.HI $8,R7
	MOVW $0x40404040,R5
	MOVW R5<<R7,R7
	MOVW hi+24(FP), R6
	ADD R14,R6
	MOVBU (R6),R5
	MOVW lo+20(FP), R6
	ADD R14<<1,R6
	MOVHU (R6),R4
	ORR R5<<16,R4
	AND $63,R4,R5
	ORR R5,R7
	MOVW R4>>6,R4
	AND $63,R4,R5
	ORR R5<<8,R7
	MOVW R4>>6,R4
	AND $63,R4,R5
	ORR R5<<16,R7
	MOVW R4>>6,R4
	ORR R4<<24,R7,R4
	MOVW $0x1fc, R6
	AND R4<<2,R6,R5
	SINGLE11
	AND R4>>6,R6,R5
	SINGLE11
	AND R4>>14,R6,R5
	SINGLE11
	AND R4>>22,R6,R5
	SINGLE11
	WORD $0xe6bf4078 // SXTH R4,R8
	WORD $0xe6bf5079 // SXTH R5,R9
	MOVW R8->16,R6
	MOVW R9->16,R7
	MOVM.IA.W [R4-R7], (R0)
	ADD $1,R14
	MOVW rows+16(FP), R4
	CMP R4,R14
	BNE row
	RET
