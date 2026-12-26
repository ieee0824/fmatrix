//go:build arm.6 && armprobe && pivotprobe && !purego

#include "textflag.h"

// SXTB16 in the order (0,2),(1,3), then SSUB16 and SADD16. Use
// an inclusive seed, including the zero mask, on every doubling.
#define TWICE \
	WORD $0xe6166f16; WORD $0xe6177f17
#define EMIT \
	MOVM.IA.W (R14),[R6,R7]; WORD $0xe6186f16; WORD $0xe6197f17; \
	MOVM.IA.W [R6,R7],(R0)

TEXT ·pivotBlock(SB),NOSPLIT,$4-24
	MOVW out+0(FP),R0
	MOVW b+4(FP),R1
	MOVW indices+8(FP),R2
	MOVW width+12(FP),R3
	MOVW anchor+16(FP),R4
	MOVW (R4),R5
	WORD $0xe68fb075
	WORD $0xe68fc475
	MOVW bias+20(FP),R4
	MOVW $0,R6
	MOVW $0,R7
	CMP $0,R4
	BEQ seed
	MOVW R11,R6
	MOVW R12,R7
	TWICE
	TWICE
	TWICE
	TWICE
seed:
	MOVW R0,R4
	MOVM.IA.W [R6,R7],(R0)
next:
	MOVBU.P 1(R2),R5
	MOVW R5<<2(R1),R5
	WORD $0xe68f8075
	WORD $0xe68f9475
	WORD $0xe6188f7b
	WORD $0xe6199f7c
	MOVW R0,R5
	MOVW R4,R14
	// Only the first prefix contains one item.
	SUB R4,R5,R6
	CMP $8,R6
	BNE pairs
	EMIT
	B advance
pairs:
	EMIT
	EMIT
	CMP R5,R14
	BNE pairs
advance:
	SUB.S $1,R3
	BNE next
	RET
