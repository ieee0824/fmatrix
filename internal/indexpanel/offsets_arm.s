//go:build arm.6 && armprobe && offsetprobe && !purego

#include "textflag.h"

TEXT ·copyUpper(SB),NOSPLIT,$0-8
	MOVW out+0(FP),R0
	MOVW fromMask8+4(FP),R1
	MOVW $15,R2
copy:
	MOVM.IA (R1),[R4,R5]
	ADD $64,R1
	MOVM.IA.W [R4,R5],(R0)
	SUB.S $1,R2
	BNE copy
	RET

// LDRD and SADD16. R1 is the first index of the current block.
// The 32-bit machine extracts fields separately without a descriptor.
#define FIRST \
	MOVW R5<<3,R5; WORD $0xe18380d5
#define MORE \
	MOVW R5<<3,R5; WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define OUTPUT \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·strideRows(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW mode+16(FP),R4
	CMP $1,R4
	BEQ nineInit
	BGT fiveInit
	MOVW $148,R11
seven:
	MOVW.P 4(R2),R4
	MOVW R4>>27,R5
	MUL R11,R5,R1
	AND $63,R4,R5
	ADD R1,R5
	ADD $424,R5
	FIRST
	MOVW R4>>13,R5
	AND $127,R5
	ADD R1,R5
	MORE
	MOVW R4>>6,R5
	AND $127,R5
	ADD $148,R1
	ADD R1,R5
	MORE
	MOVW R4>>20,R5
	AND $127,R5
	ADD $148,R1
	ADD R1,R5
	MORE
	OUTPUT
	BNE seven
	RET
nineInit:
	MOVW $641,R11
nine:
	MOVW.P 4(R2),R4
	MOVW R4>>28,R5
	MUL R11,R5,R1
	MOVW R4<<22,R5
	ADD R5>>22,R1,R5
	ADD $1,R5
	FIRST
	MOVW R4<<4,R5
	ADD R11,R1
	ADD R5>>23,R1,R5
	MORE
	MOVW R4<<13,R5
	ADD R11,R1
	ADD R5>>23,R1,R5
	MORE
	OUTPUT
	BNE nine
	RET
fiveInit:
	MOVW $49,R11
five:
	MOVW.P 4(R2),R4
	MOVW R4>>27,R5
	MUL R11,R5,R1
	AND $63,R4,R5
	ADD R1,R5
	ADD $1,R5
	FIRST
	MOVW R4>>11,R5
	AND $31,R5
	ADD R11,R1
	ADD R1,R5
	MORE
	MOVW R4>>22,R5
	AND $31,R5
	ADD R11,R1
	ADD R1,R5
	MORE
	MOVW R4>>6,R5
	AND $31,R5
	ADD R11,R1
	ADD R1,R5
	MORE
	MOVW R4>>17,R5
	AND $31,R5
	ADD R11,R1
	ADD R1,R5
	MORE
	OUTPUT
	BNE five
	RET

// The tight stream has no alignment guarantee. The padded stream
// is halfword-aligned, and permits three LDRH for each row.
#define THREE \
	AND R4<<3,R12,R5; WORD $0xe18380d5; \
	AND R4>>10,R12,R5; WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17; \
	MOVW R4>>26,R5; ORR R1<<6,R5; MORE; OUTPUT

TEXT ·rankRows(SB),NOSPLIT,$4-17
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+12(FP),R14
	MOVBU padded+16(FP),R4
	MOVW $0xfff8,R12
	CMP $0,R4
	BNE padded
tight:
	MOVBU.P 1(R2),R4
	MOVBU.P 1(R2),R5
	MOVBU.P 1(R2),R6
	MOVBU.P 1(R2),R7
	MOVBU.P 1(R2),R1
	ORR R5<<8,R4
	ORR R6<<16,R4
	ORR R7<<24,R4
	THREE
	BNE tight
	RET
padded:
	MOVHU.P 2(R2),R4
	MOVHU.P 2(R2),R5
	MOVHU.P 2(R2),R1
	ORR R5<<16,R4
	AND $255,R1
	THREE
	BNE padded
	RET
