//go:build arm.6 && !purego && (!armprobe || (onecolprobe && tritprobe && code16probe && statesprobe))

#include "textflag.h"

// R0 dst, R1 right, R2 list cursor, R3 rows. Both skips are computed
// from the signed coefficients in PackTrit. R7 reads signed bytes.
// A32 loads R7 := *(int8*)(R1+R7) before the 32-bit subtraction.
#define READ MOVBU.P 1(R2),R7; WORD $0xe19170d7
#define NEG READ; SUB R7,R8
#define POS READ; ADD R7,R8
#define TWICE(x) x; x
#define FOUR(x) TWICE(x); TWICE(x)
#define BLOCK(x) FOUR(x); FOUR(x); FOUR(x); FOUR(x)
#define RUN(x) BLOCK(x); BLOCK(x); BLOCK(x); BLOCK(x)
#define ALL(x) RUN(x); RUN(x)

TEXT ·tritRawOneARM(SB),NOSPLIT,$0-16
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
row:
	MOVBU.P 1(R2),R4
	MOVBU.P 1(R2),R5
	MOVW $0,R8
	CMP $128,R4
	CMP.LS $128,R5
	ADD R4<<1,R4
	ADD R5<<1,R5
	WORD $0x908ff104 // ADDLS PC,PC,R4,LSL #2
	RET
	ALL(NEG)
	WORD $0xe08ff105 // ADD PC,PC,R5,LSL #2
	RET
	ALL(POS)
	MOVW.P R8,4(R0)
	SUB.S $1,R3
	BNE row
	RET
