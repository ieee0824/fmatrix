//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// ABI0 leaf. R0 table, R1 program, R2 count, R3 instruction.
// x,y,z address 8-byte cells. The 4088 mask extracts all 9 index bits.
// Neither source can be read after the store: z may equal either or both.
// The following slot reads its inputs only after this slot has committed.
#define OPEN \
	MOVW $table+0(FP),R3; MOVM.IA (R3),[R0-R2]; \
	MOVW $4080,R12; ORR $8,R12

// The first block omits r = -count & 7 slots. 11*r = 3*r + 8*r.
// PC at ADD points past RET, directly at the first 11-word slot.
#define ENTER \
	RSB $0,R2,R4; AND $7,R4; ADD R4<<1,R4,R5; ADD R4<<3,R5,R5; \
	WORD $0xe08ff105; RET

// LDRD R6,[R0,R4] and LDRD R8,[R0,R5] fetch both lane pairs.
#define READ \
	MOVW.P 4(R1),R3; AND R3<<3,R12,R4; AND R3>>6,R12,R5; \
	WORD $0xe18060d4; WORD $0xe18080d5

// MOVS yields 8*z and C = bit 19. SADD16 and SSUB16 leave C intact.
// For either sign the final STRD uses the original table base.
#define SINGLE \
	READ; MOVW.S R3>>20,R4; \
	WORD $0x36166f18; WORD $0x36177f19; \
	WORD $0x26166f78; WORD $0x26177f79; WORD $0xe18060f4

// A signed y slot makes the update itself an addition. R11 remains zero.
// Store the new R6:R7 and the halfword-wise inverse R8:R9 together.
#define DUAL \
	READ; ADD R3>>20,R0,R4; \
	WORD $0xe6166f18; WORD $0xe6177f19; \
	WORD $0xe61b8f76; WORD $0xe61b9f77; MOVM.IA [R6-R9],(R4)

TEXT ·tritBuildARM(SB),NOSPLIT,$0-12
	OPEN
	ENTER
single:
	SINGLE; SINGLE; SINGLE; SINGLE
	SINGLE; SINGLE; SINGLE; SINGLE
	SUB.S $8,R2
	BGT single
	RET

TEXT ·tritBuildDualARM(SB),NOSPLIT,$0-12
	OPEN
	MOVW $0,R11
	ENTER
dual:
	DUAL; DUAL; DUAL; DUAL
	DUAL; DUAL; DUAL; DUAL
	SUB.S $8,R2
	BGT dual
	RET
