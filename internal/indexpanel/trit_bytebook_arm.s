//go:build arm.6 && !purego && (!armprobe || bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe)

#include "textflag.h"

// R1 consumes aligned words, R3 descending headers and tail bytes.
// All four layouts share one positive table reader. In a plain layout
// first accumulate the negative lists and negate exactly once per row.
#define CLEAR MOVW $0,R8; MOVW $0,R9
#define NEGATE MOVW $0,R5; WORD $0xe6158f78; WORD $0xe6159f79
#define EMIT(loop) \
	MOVW end-4(SP),R12; WORD $0xe6bf6078; WORD $0xe6bf7079; \
	MOVW R8->16,R8; MOVW R9->16,R9; MOVM.IA.W [R6-R9],(R0); \
	CMP R12,R0; BNE loop; RET
#define GET WORD $0xe18260d5
#define PLUS WORD $0xe6188f16; WORD $0xe6199f17
#define QUAD \
	MOVW.P 4(R1),R4; AND R4<<3,R11,R5; GET; AND R4>>5,R11,R5; PLUS; \
	GET; AND R4>>13,R11,R5; PLUS; GET; AND R4>>21,R11,R5; PLUS; GET; PLUS
#define Q4 QUAD; QUAD; QUAD; QUAD
#define Q16 Q4; Q4; Q4; Q4
#define SINGLE MOVBU.W -1(R3),R5; MOVW R5<<3,R5; GET; PLUS
#define S2 SINGLE; SINGLE
#define S4 S2; S2
#define S8 S4; S4
#define S16 S8; S8
#define S32 S16; S16
#define S64 S32; S32

TEXT ·tritByteBookARM(SB),NOSPLIT,$4-24
	MOVW $dst+0(FP),R6
	MOVM.IA (R6),[R0-R5]
	ADD R1,R3
	ADD R4<<4,R0,R4
	MOVW R4,end-4(SP)
	MOVW $2048,R11
	SUB $8,R11
	CMP $3,R5
	WORD $0x908ff105
	RET
	B dual
	B plain
	B dualWide
	B plainWide
dual:
	CLEAR
	BL list
	EMIT(dual)
plain:
	CLEAR
	BL list
	NEGATE
	BL list
	EMIT(plain)
dualWide:
	CLEAR
	BL list
	ADD $2048,R2
	BL list
	SUB $2048,R2
	EMIT(dualWide)
plainWide:
	CLEAR
	BL list
	ADD $2048,R2
	BL list
	NEGATE
	BL list
	SUB $2048,R2
	BL list
	EMIT(plainWide)

// For h=-1-t the PC at ADDMI is four words past list, so an offset
// of -5*(t+1) lands t slots before the return. Cover all negative bytes
// although the encoder takes this path only for t<8.
	S64; S32; S16; S8; S4; S2; SINGLE
	WORD $0xe1a0f00e
list:
	MOVB.W -1(R3),R12
	ADD.S R12<<2,R12,R5
	WORD $0x408ff105
	// Nonnegative h=131-t. Skip h>>2 word slots then h&3 tail slots.
	MOVW R12>>2,R5
	ADD R5<<4,R5
	WORD $0xe08ff105
	WORD $0
	Q16; Q16
tail:
	AND $3,R12,R5
	ADD R5<<2,R5
	WORD $0xe08ff105
	WORD $0
	SINGLE; SINGLE; SINGLE
	WORD $0xe1a0f00e
