//go:build arm.6 && armprobe && splitprobe && !purego

#include "textflag.h"

#define EXTEND \
	MOVM.IA.W (R11),[R6,R7]; WORD $0xe6186f16; WORD $0xe6197f17; MOVM.IA.W [R6,R7],(R0)
TEXT ·splitStrip(SB),NOSPLIT,$0-20
	MOVW out+0(FP),R0
	MOVW pairs+4(FP),R1
	MOVW other+8(FP),R2
	MOVW width+12(FP),R3
	MOVW rows+16(FP),R4
strip:
	MOVW.P 4(R2),R6
	WORD $0xe68f8076
	WORD $0xe68f9476
	MOVW R1,R11
	SUB $1,R3,R12
	EXTEND
two:
	EXTEND
	EXTEND
	SUB.S $2,R12
	BNE two
	SUB.S $1,R4
	BNE strip
	RET

// An odd stride permits only byte alignment. Read exactly 11 bytes.
// The two predicated paths select pair/pair or triple/single.
#define PLUS WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define THREE \
	MOVBU.P 1(R2),R4; MOVBU.P 1(R2),R5; MOVBU.P 1(R2),R6; \
	ORR R5<<8,R4; ORR R6<<16,R4
#define TWO_IDS \
	THREE; MOVW R4>>21,R7; CMP $7,R7; MOVW R4>>9,R5; BIC $7,R5; \
	ADD.NE R11,R5; AND.EQ R4>>4,R12,R5; PLUS; \
	MOVW R4<<20,R5; MOVW R5>>17,R5; AND.EQ $0x3f8,R5; ADD.EQ R1,R5; ADD.NE R11,R5; PLUS

TEXT ·sevenCompact(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW codes+4(FP),R2
	MOVW table+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW single+16(FP),R1
	MOVW R1<<3,R1
	MOVW $0x1fff8,R12
	MOVW $33600,R11
loop:
	THREE
	MOVBU.P 1(R2),R5
	ORR R5<<24,R4
	AND R4<<3,R12,R5
	WORD $0xe18380d5
	AND R4>>11,R12,R5
	PLUS
	MOVBU.P 1(R2),R5
	MOVW R4>>28,R4
	ORR R5<<4,R4
	ADD R4<<3,R11,R5
	PLUS
	TWO_IDS
	TWO_IDS
	WORD $0xe6bf4078
	WORD $0xe6bf5079
	MOVW R8->16,R6
	MOVW R9->16,R7
	MOVM.IA.W [R4-R7],(R0)
	SUB.S $1,R14
	BNE loop
	RET
