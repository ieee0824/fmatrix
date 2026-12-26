//go:build arm.6 && armprobe && elevenprobe && !purego

#include "textflag.h"

// Same pair table and lane order as quotaRows. Decode the singleton
// word from the two narrow streams and the one free bit in word 0.
#define PAIR11 \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define SINGLE11 \
	WORD $0xe7915005; WORD $0xe6888075; WORD $0xe6899475

TEXT ·elevenRows(SB),NOSPLIT,$4-32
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
	AND $0x100000, R4, R5
	MOVW R5, top-4(SP)
	MOVW.P 4(R2), R4
	AND R4<<3, R12, R5
	PAIR11
	AND R4>>7, R11, R5
	PAIR11
	AND R4>>18, R11, R5
	PAIR11
	MOVW hi+24(FP), R7
	ADD R14,R7
	MOVBU (R7), R5
	MOVW top-4(SP), R6
	ORR R6>>12, R5
	MOVW upper+28(FP), R7
	WORD $0xe7977105 // LDR R7,[R7,R5,LSL #2]
	MOVW lo+20(FP), R6
	ADD R14<<1, R6
	MOVHU (R6), R4
	ORR R4<<8,R4
	MOVW $0x00ff00ff,R6
	AND R6,R4
	ORR R4<<4,R4
	MOVW $0x0f0f0f0f,R6
	AND R6,R4
	ORR R7,R4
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
