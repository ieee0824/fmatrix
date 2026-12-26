//go:build arm.6 && armprobe && circletenprobe && !purego

#include "textflag.h"

// A low byte, a mask bit and a nibble give the 13-bit index.
#define INDEX \
	AND $255,R4,R5; AND $15,R11,R6; ORR R6<<9,R5; \
	TST $1,R12; ORR.NE $256,R5; MOVW R5<<3,R5
#define ADVANCE \
	MOVW R4>>8,R4; MOVW R11>>4,R11; MOVW R12>>1,R12
#define PAIR \
	INDEX; WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·circleTenRows(SB),NOSPLIT,$4-24
	MOVW dst+0(FP), R0
	MOVW low+4(FP), R1
	MOVW tags+8(FP), R2
	MOVW table+16(FP), R3
	MOVW rows+20(FP), R14
loop:
	MOVHU.P 2(R2), R12
	MOVW high+12(FP), R6
	MOVW.P 4(R1), R4
	MOVW R12>>7,R5
	WORD $0xe796b105 // LDR R11,[R6,R5,LSL #2]
	AND $127,R12
	AND $255,R4,R5
	MOVW R4>>8,R6
	AND $255,R6
	CMP R6,R5
	ORR.HI $128,R12
	INDEX
	WORD $0xe18380d5 // LDRD R8,R9,[R3,R5]
	ADVANCE
	PAIR
	ADVANCE
	PAIR
	ADVANCE
	PAIR
	MOVW.P 4(R1),R4
	MOVW R11>>4,R11
	MOVW R12>>1,R12
	PAIR
	ADVANCE
	PAIR
	ADVANCE
	PAIR
	ADVANCE
	PAIR
	WORD $0xe6bf4078
	WORD $0xe6bf5079
	MOVW R8->16,R6
	MOVW R9->16,R7
	MOVM.IA.W [R4-R7],(R0)
	SUB.S $1,R14
	BNE loop
	RET
