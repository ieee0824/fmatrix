//go:build arm.6 && armprobe && adjacentprobe && !purego

#include "textflag.h"

// The table uses quotaFill's interleaved lane order (0,2), (1,3).
// R5 holds a byte offset. Add a doubleword to both halfword sums.
#define PAIR \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17

// Keep three aligned 32-bit loads per row, joining the two 12-bit
// fields at bit offsets 24 and 60. One schedule on this architecture.
TEXT ·adjacentRows(SB),NOSPLIT,$4-20
	MOVW dst+0(FP), R0
	MOVW codes+4(FP), R2
	MOVW table+8(FP), R3
	MOVW rows+12(FP), R14
	MOVW $0x3ff8, R1
	MOVW $0xfff8, R11
	MOVW $0x7ff8, R12
loop:
	MOVW.P 4(R2), R4
	AND R4<<3, R1, R5
	WORD $0xe18380d5 // LDRD R8,R9,[R3,R5]
	AND R4>>8, R11, R5
	PAIR
	MOVW R4>>24, R5
	MOVW.P 4(R2), R4
	ORR R4<<8, R5
	AND R5<<3, R12, R5
	PAIR
	AND R4>>1, R12, R5
	PAIR
	AND R4>>13, R12, R5
	PAIR
	MOVW R4>>28, R5
	MOVW.P 4(R2), R4
	ORR R4<<4, R5
	AND R5<<3, R12, R5
	PAIR
	AND R4>>5, R12, R5
	PAIR
	AND R4>>17, R12, R5
	PAIR
	WORD $0xe6bf4078 // SXTH R4,R8
	WORD $0xe6bf5079 // SXTH R5,R9
	MOVW R8->16, R6
	MOVW R9->16, R7
	MOVM.IA.W [R4-R7], (R0)
	SUB.S $1, R14
	BNE loop
	RET
