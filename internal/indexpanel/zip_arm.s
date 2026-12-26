//go:build arm.6 && armprobe && rivalprobe && !purego

#include "textflag.h"

// R11 and R12 each hold two indices at offsets 0,12.
// The second pair of indices starts at bit 26 in the Go format.
// Replicate x within a word, then rotate by 10 = 26 mod 16.
#define ZIP_BEGIN(delta) \
	MOVW.P 4(R2),R4; AND $127,R4,R5; \
	ADD $delta,R3,R1; MOVW R5<<3,R5; WORD $0xe18180d5; \
	MOVW high+12(FP),R1; MOVW $0xff8,R5; AND R4>>4,R5; WORD $0xe18160d5; \
	MOVW R7<<6,R12; ORR R6>>26,R12; \
	AND $127,R4,R1; ORR R1<<12,R1; ADD R6,R1,R11; ADD R1,R12; \
	MOVW R4>>16,R4; ORR R4<<16,R4; MOVW $0x303303,R5; AND R4,R5,R6; AND R4->10,R5,R7
#define ZIP_SUB \
	WORD $0xe18360d5; WORD $0xe6188f76; WORD $0xe6199f77
#define ZIP_END \
	MOVW $0x3ff8,R1; AND R11<<3,R1,R5; ZIP_SUB; AND R11>>9,R1,R5; ZIP_SUB; \
	AND R12<<3,R1,R5; ZIP_SUB; AND R12>>9,R1,R5; ZIP_SUB; \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·zipRows(SB),NOSPLIT,$4-21
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+16(FP),R14
	MOVBU carry+20(FP),R5
	CMP $0,R5
	BNE carryInit
normal:
	ZIP_BEGIN(15360)
	ADD R6,R11
	ADD R7,R12
	MOVW $0x7f07f,R5
	MOVW $0xf00f00,R6
	AND R6,R11,R1
	AND R5,R11
	ORR R1>>1,R11
	AND R6,R12,R1
	AND R5,R12
	ORR R1>>1,R12
	ZIP_END
	BNE normal
	RET
carryInit:
	SUB $1024,R3
carryLoop:
	ZIP_BEGIN(16384)
	MOVW $0x3003,R5
	BIC R5,R6,R1
	AND R5,R6
	ADD R1>>1,R6
	ADD R6,R11
	BIC R5,R7,R1
	AND R5,R7
	ADD R1>>1,R7
	ADD R7,R12
	ZIP_END
	BNE carryLoop
	RET
