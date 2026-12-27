//go:build arm.6 && armprobe && (quickprobe || partialprobe) && !purego

#include "textflag.h"

// Every 16-bit lane wraps independently. Delta can be on a stack
// aligned only to 4 bytes, so read words with LDM, not LDRD.
#define SUM WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·projectionBlock(SB),NOSPLIT,$0-20
	MOVW dst+0(FP),R0
	MOVW seed_lo+4(FP),R8
	MOVW seed_hi+8(FP),R9
	MOVW delta+12(FP),R1
	MOVW width+16(FP),R2
	MOVW R0,R3
	MOVM.IA.W [R8,R9],(R0)
bit:
	MOVM.IA.W (R1),[R6,R7]
	MOVW R3,R4
	MOVW R0,R5
prefix:
	MOVM.IA.W (R4),[R8,R9]
	SUM
	MOVM.IA.W [R8,R9],(R0)
	CMP R5,R4
	BNE prefix
	SUB.S $1,R2
	BNE bit
	RET

// Widths (q+j)/g, widest fields last. A zero-padded high field
// may share code with its one-bit wider neighbour. Memory is
// (0,1),(2,3), unlike pivotBlock, and the output is four int32s.
#define START(width) \
	MOVW.P 4(R2),R4; MOVW R4<<(32-width),R5; MOVW R5>>(32-width),R5; \
	MOVW R5<<3,R5; WORD $0xe18380d5
#define MORE(base) ADD $base,R5; MOVW R5<<3,R5; WORD $0xe18360d5; SUM
#define MID(start,width,base) \
	MOVW R4<<(32-start-width),R5; MOVW R5>>(32-width),R5; MORE(base)
#define LAST(start,base) \
	MOVW R4>>start,R5; MORE(base); \
	WORD $0xe6bf4078; MOVW R8->16,R5; WORD $0xe6bf6079; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·projectionWords(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW words+4(FP),R2
	MOVW table+8(FP),R3
	MOVW count+12(FP),R14
	MOVW id+16(FP),R4
	CMP $0,R4
	BEQ scan8x8
	CMP $1,R4
	BEQ scan8x8
	CMP $2,R4
	BEQ scan8x9
	CMP $3,R4
	BEQ scan9x9
	CMP $4,R4
	BEQ scan9x9
	CMP $5,R4
	BEQ scan9x10
	CMP $6,R4
	BEQ scan10x10
	CMP $7,R4
	BEQ scan10x10
	CMP $8,R4
	BEQ scan10x11
	CMP $9,R4
	BEQ scan6x6x6
	CMP $10,R4
	BEQ scan6x6x6
	CMP $11,R4
	BEQ scan6x6x7
	CMP $12,R4
	BEQ scan6x7x7
	CMP $13,R4
	BEQ scan7x7x7
	CMP $14,R4
	BEQ scan7x7x7
	CMP $15,R4
	BEQ scan7x7x8
	CMP $16,R4
	BEQ scan7x8x8
	CMP $17,R4
	BEQ scan8x8x8
	UNDEF
scan8x8:
	START(8)
	MID(8,8,256)
	LAST(16,512)
	BNE scan8x8
	RET
scan8x9:
	START(8)
	MID(8,9,256)
	LAST(17,768)
	BNE scan8x9
	RET
scan9x9:
	START(9)
	MID(9,9,512)
	LAST(18,1024)
	BNE scan9x9
	RET
scan9x10:
	START(9)
	MID(9,10,512)
	LAST(19,1536)
	BNE scan9x10
	RET
scan10x10:
	START(10)
	MID(10,10,1024)
	LAST(20,2048)
	BNE scan10x10
	RET
scan10x11:
	START(10)
	MID(10,11,1024)
	LAST(21,3072)
	BNE scan10x11
	RET
scan6x6x6:
	START(6)
	MID(6,6,64)
	MID(12,6,128)
	LAST(18,192)
	BNE scan6x6x6
	RET
scan6x6x7:
	START(6)
	MID(6,6,64)
	MID(12,7,128)
	LAST(19,256)
	BNE scan6x6x7
	RET
scan6x7x7:
	START(6)
	MID(6,7,64)
	MID(13,7,192)
	LAST(20,320)
	BNE scan6x7x7
	RET
scan7x7x7:
	START(7)
	MID(7,7,128)
	MID(14,7,256)
	LAST(21,384)
	BNE scan7x7x7
	RET
scan7x7x8:
	START(7)
	MID(7,7,128)
	MID(14,8,256)
	LAST(22,512)
	BNE scan7x7x8
	RET
scan7x8x8:
	START(7)
	MID(7,8,128)
	MID(15,8,384)
	LAST(23,640)
	BNE scan7x8x8
	RET
scan8x8x8:
	START(8)
	MID(8,8,256)
	MID(16,8,512)
	LAST(24,768)
	BNE scan8x8x8
	RET
