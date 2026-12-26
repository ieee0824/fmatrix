//go:build arm.6 && armprobe && (holesprobe || quickprobe) && !purego

#include "textflag.h"

// A 24-bit record may not start at a halfword or word boundary.
#define START(width) \
	MOVBU.P 1(R2),R4; MOVBU.P 1(R2),R5; MOVBU.P 1(R2),R6; \
	ORR R5<<8,R4; ORR R6<<16,R4; \
	MOVW R4<<(32-width),R5; MOVW R5>>(32-width),R5; \
	MOVW R5<<3,R5; WORD $0xe18380d5
#define MORE(base) \
	ADD $base,R5; MOVW R5<<3,R5; WORD $0xe18360d5; \
	WORD $0xe6188f16; WORD $0xe6199f17
#define MID(start,width,base) \
	MOVW R4<<(32-start-width),R5; MOVW R5>>(32-width),R5; MORE(base)
// Undo (0,2),(1,3) from A32 pivotBlock.
#define LAST(start,base) \
	MOVW R4>>start,R5; MORE(base); \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·shortRows(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R2
	MOVW w+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW id+16(FP),R4
	CMP $0,R4
	BEQ bits19x2
	CMP $1,R4
	BEQ bits19x3
	CMP $2,R4
	BEQ bits19x4
	CMP $3,R4
	BEQ bits20x2
	CMP $4,R4
	BEQ bits20x3
	CMP $5,R4
	BEQ bits20x4
	CMP $6,R4
	BEQ bits20x2
	CMP $7,R4
	BEQ bits21x3
	// bits20x4 and bits21x4 share the same field starts.
bits20x4:
	START(5)
	MID(5,5,32)
	MID(10,5,64)
	LAST(15,96)
	BNE bits20x4
	RET
bits19x2:
	START(9)
	LAST(9,512)
	BNE bits19x2
	RET
bits19x3:
	START(6)
	MID(6,6,64)
	LAST(12,128)
	BNE bits19x3
	RET
bits19x4:
	START(4)
	MID(4,5,16)
	MID(9,5,48)
	LAST(14,80)
	BNE bits19x4
	RET
bits20x2:
	START(10)
	LAST(10,1024)
	BNE bits20x2
	RET
bits20x3:
	START(6)
	MID(6,7,64)
	LAST(13,192)
	BNE bits20x3
	RET
bits21x3:
	START(7)
	MID(7,7,128)
	LAST(14,256)
	BNE bits21x3
	RET

// 33, 35 and 39 meaningful bits in exactly five bytes. Group starts
// are fixed for the three wide controls. Avoid unaligned word loads.
#define WIDE(width) \
	MOVBU.P 1(R2),R4; MOVBU.P 1(R2),R5; MOVBU.P 1(R2),R6; MOVBU.P 1(R2),R7; \
	MOVBU.P 1(R2),R12; ORR R5<<8,R4; ORR R6<<16,R4; ORR R7<<24,R4; \
	MOVW R4<<(32-width),R5; MOVW R5>>(32-width),R5; MOVW R5<<3,R5; WORD $0xe18380d5
#define HIGH(start,base) \
	MOVW R4>>start,R5; ORR R12<<(32-start),R5; MORE(base); \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·wideRows(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R2
	MOVW w+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW q+16(FP),R4
	CMP $33,R4
	BEQ bits33
	CMP $35,R4
	BEQ bits35
bits39:
	WIDE(13)
	MID(13,13,8192)
	HIGH(26,16384)
	BNE bits39
	RET
bits33:
	WIDE(11)
	MID(11,11,2048)
	HIGH(22,4096)
	BNE bits33
	RET
bits35:
	WIDE(11)
	MID(11,12,2048)
	HIGH(23,6144)
	BNE bits35
	RET
