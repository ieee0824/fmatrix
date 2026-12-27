//go:build arm.6 && armprobe && nestedprobe && !purego

#include "textflag.h"

// The same signed halfword lane order as quotaFill. Rank offsets are
// scaled by eight. No pair or single read crosses the operand bounds.
#define ADDPAIR \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define ADDSINGLE \
	WORD $0xe7915105; WORD $0xe6888075; WORD $0xe6899475
#define SIX \
	MOVW.P 4(R2),R4; AND R4<<3,R12,R5; WORD $0xe18380d5; \
	AND R4>>7,R12,R5; ADDPAIR; MOVW R4>>17,R5; BIC $7,R5; ADDPAIR; \
	MOVW.P 4(R2),R4; AND R4<<3,R12,R5; ADDPAIR; \
	AND R4>>7,R11,R5; ADDPAIR; AND R4>>18,R11,R5; ADDPAIR
#define NARROW \
	MOVW lo+24(FP),R4; ADD R14<<1,R4; MOVHU (R4),R4; \
	MOVW hi+28(FP),R5; ADD R14,R5; MOVBU (R5),R5; ORR R5<<16,R4
#define TWO \
	AND R4<<3,R12,R5; ADDPAIR; MOVW R4>>7,R5; BIC $7,R5; ADDPAIR
#define THREE \
	AND R4<<3,R12,R5; ADDPAIR; MOVW R4>>10,R5; AND $127,R5; ADDSINGLE; \
	MOVW R4>>17,R5; ADDSINGLE
#define STORE \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0)
#define NEXT \
	ADD $1,R14; MOVW rows+16(FP),R4; CMP R4,R14

TEXT ·nestedRows(SB),NOSPLIT,$4-32
	MOVW dst+0(FP), R0
	MOVW b+4(FP), R1
	MOVW codes+8(FP), R2
	MOVW table+12(FP), R3
	MOVW $0x3ff8, R11
	MOVW $0x1ff8, R12
	MOVW rows+16(FP), R14
	MOVW pairs+20(FP), R4
	MOVW lo+24(FP), R5
	CMP $7,R4
	BNE eight
	CMP $0,R5
	BNE short7
full7:
	SIX
	MOVW.P 4(R2),R4
	THREE
	STORE
	SUB.S $1,R14
	BNE full7
	RET
short7:
	MOVW $0,R14
narrow7:
	SIX
	NARROW
	THREE
	STORE
	NEXT
	BNE narrow7
	RET
eight:
	CMP $0,R5
	BNE short8
full8:
	SIX
	MOVW.P 4(R2),R4
	TWO
	STORE
	SUB.S $1,R14
	BNE full8
	RET
short8:
	MOVW $0,R14
narrow8:
	SIX
	NARROW
	TWO
	STORE
	NEXT
	BNE narrow8
	RET
