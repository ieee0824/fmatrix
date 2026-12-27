//go:build arm.6 && armprobe && tripleprobe && !purego

#include "textflag.h"

// All table entries have the interleaved halfword order (0,2),(1,3).
#define SINGLE \
	MOVW.P 4(R1),R5; WORD $0xe68f8075; WORD $0xe68f9475; MOVM.IA.W [R8,R9],(R0)
TEXT ·tripleSingles(SB),NOSPLIT,$0-8
	MOVW out+0(FP),R0
	MOVW b+4(FP),R1
	MOVW $32,R2
singles:
	SINGLE
	SINGLE
	SINGLE
	SINGLE
	SUB.S $1,R2
	BNE singles
	RET

#define TRIPLE \
	MOVM.IA.W (R11),[R6,R7]; WORD $0xe6186f16; WORD $0xe6197f17; \
	MOVM.IA.W [R6,R7],(R0)
TEXT ·tripleBlock(SB),NOSPLIT,$0-16
	MOVW out+0(FP),R0
	MOVW pairs+4(FP),R1
	MOVW fromZ2+8(FP),R2
	MOVW n+12(FP),R3
	MOVW $2,R4
	MOVW $1,R5
block:
	MOVW.P 4(R2),R6
	WORD $0xe68f8076
	WORD $0xe68f9476
	MOVW R1,R11
	MOVW R5,R12
	TST $1,R12
	BEQ two
	TRIPLE
	SUB.S $1,R12
	BEQ advance
two:
	TRIPLE
	TRIPLE
	SUB.S $2,R12
	BNE two
advance:
	ADD R4,R5
	ADD $1,R4
	CMP R3,R4
	BLT block
	RET

// LOW and HIGH differ only in the base of LDRD (R3 or R11).
#define LOW \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define HIGH \
	WORD $0xe18b60d5; WORD $0xe6188f16; WORD $0xe6199f17
#define OUTPUT \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·tripleEight(SB),NOSPLIT,$4-16
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW $0x7ff8,R12
	MOVW $10912,R11
	ADD R3,R11
loop8:
	MOVW.P 4(R2),R4
	AND R4<<3,R12,R5
	WORD $0xe18380d5
	AND R4>>9,R12,R5
	LOW
	MOVW R4>>24,R5
	MOVW.P 4(R2),R4
	ORR R4<<8,R5
	AND R5<<3,R12,R5
	LOW
	AND R4>>1,R12,R5
	LOW
	AND R4>>13,R12,R5
	HIGH
	MOVW R4>>28,R5
	MOVW.P 4(R2),R4
	ORR R4<<4,R5
	AND R5<<3,R12,R5
	HIGH
	AND R4>>5,R12,R5
	HIGH
	AND R4>>17,R12,R5
	HIGH
	OUTPUT
	BNE loop8
	RET

TEXT ·tripleSeven(SB),NOSPLIT,$4-16
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW $0x1fff8,R12
	MOVW $0xfff8,R1
	MOVW $33600,R11
	ADD R3,R11
loop7:
	MOVW.P 4(R2),R4
	AND R4<<3,R12,R5
	WORD $0xe18380d5
	AND R4>>11,R12,R5
	LOW
	MOVW.P 4(R2),R4
	AND R4<<3,R1,R5
	LOW
	AND R4>>10,R1,R5
	LOW
	MOVW R4>>26,R5
	MOVW.P 4(R2),R4
	AND $63,R4,R6
	ORR R6<<6,R5
	MOVW R5<<3,R5
	HIGH
	AND R4>>3,R1,R5
	HIGH
	AND R4>>16,R1,R5
	HIGH
	OUTPUT
	BNE loop7
	RET
