//go:build arm.6 && !purego

#include "textflag.h"

// A pair P(x) packs signed halfwords [x,-x]. R4=x, R5=y, R6=x+y,
// R7=x-y. PKHBT forms a pair only after widening the signed input.
#define PAIRS \
	MOVB.P 1(R1),R4; MOVB.P 1(R1),R5; \
	RSB $0,R4,R9; WORD $0xe6844819; \
	RSB $0,R5,R9; WORD $0xe6855819; \
	WORD $0xe6146f15; WORD $0xe6147f75

// R3 is always zero. Emit P(0), P(x), P(y), P(x+y), P(x-y), P(z),
// then add/subtract the four nonzero forms from z in that order.
#define TRIO \
	PAIRS; MOVB.P 1(R1),R8; RSB $0,R8,R9; WORD $0xe6888819; \
	MOVM.IA.W [R3-R8],(R0); \
	WORD $0xe6189f14; WORD $0xe618bf74; WORD $0xe618cf15; WORD $0xe618ef75; \
	MOVM.IA.W [R9,R11,R12,R14],(R0); \
	WORD $0xe6189f16; WORD $0xe618bf76; WORD $0xe618cf17; WORD $0xe618ef77; \
	MOVM.IA.W [R9,R11,R12,R14],(R0)
#define EIGHT TRIO; TRIO; PAIRS; MOVM.IA.W [R4-R7],(R0)

TEXT ·buildTritsARM(SB),NOSPLIT,$4-8
	MOVW $w+0(FP),R3
	MOVM.IA (R3),[R0-R1]
	MOVW $8,R2
	MOVW $0,R3
build8:
	EIGHT; EIGHT
	SUB.S $1,R2
	BNE build8
	RET

// Each 16-bit input field holds a negative 5-bit displacement,
// a positive 5-bit displacement and a positive 6-bit displacement.
// Extract the displacement in bytes, always even. LDRSH is signed.
#define LOOK(a,b,c) \
	AND a,R11,R6; AND b,R11,R7; WORD $0xe11260f6; \
	AND c,R12,R8; WORD $0xe19270f7; WORD $0xe19280f8
#define LOW(r) LOOK(r<<1,r>>4,r>>9)
#define HIGH(r) LOOK(r>>15,r>>20,r>>25)
#define SUM3 ADD R6,R9; ADD R7,R9; ADD R8,R9
#define SUM2 ADD R7,R6,R9; ADD R8,R9
#define NEXT ADD $128,R2
#define LEFT2 MOVM.IA.W (R1),[R4-R5]
#define HEAD(r) LOW(r); NEXT; SUM3
#define TAIL(r) HIGH(r); NEXT; SUM3
#define MIDDLE LEFT2; HEAD(R4); TAIL(R4); HEAD(R5); TAIL(R5)

TEXT ·scanTritsARM(SB),NOSPLIT,$0-16
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD $56,R2
	MOVW $62,R11
	MOVW $126,R12
row:
	LEFT2
	LOW(R4); NEXT; SUM2
	TAIL(R4); HEAD(R5); TAIL(R5)
	MIDDLE; MIDDLE
	LEFT2
	HEAD(R4); TAIL(R4); HEAD(R5)
	HIGH(R5); SUB $1920,R2; SUM3
	MOVW.P R9,4(R0)
	SUB.S $1,R3
	BNE row
	RET

// Sign-only banks hold ordinary subset sums. R4 initially holds [0,x0],
// and R5,R6,R8,R9,(R11) hold [xj,xj]. Each STM emits eight subsets.
#define FIRST5 \
	MOVB.P 1(R1),R4; MOVB.P 1(R1),R5; MOVB.P 1(R1),R6; \
	SLL $16,R4,R4; WORD $0xe6855815; WORD $0xe6866816; \
	MOVB.P 1(R1),R8; MOVB.P 1(R1),R9; \
	WORD $0xe6888818; WORD $0xe6899819
#define FIRST6 FIRST5; MOVB.P 1(R1),R11; WORD $0xe68bb81b
#define EMIT8 MOVM.IA.W [R4-R7],(R0)
#define BASE8 \
	WORD $0xe6145f15; WORD $0xe6157f16; WORD $0xe6146f16; EMIT8
#define STEP8 \
	WORD $0xe6144f18; WORD $0xe6155f18; WORD $0xe6166f18; WORD $0xe6177f18; EMIT8
#define STEP12 \
	WORD $0xe6144f1c; WORD $0xe6155f1c; WORD $0xe6166f1c; WORD $0xe6177f1c; EMIT8
#define STEP11 \
	WORD $0xe6144f1b; WORD $0xe6155f1b; WORD $0xe6166f1b; WORD $0xe6177f1b; EMIT8
// Bit 3 changes the high subset by x3. The next transitions add
// x4-x3 and, when present, x5-x4-x3.
#define BANK32 BASE8; STEP8; WORD $0xe619cf78; STEP12; STEP8
#define WIDTH5 FIRST5; BANK32; ADD R7->16,R3
#define WIDTH6 \
	FIRST6; BANK32; WORD $0xe61bbf79; WORD $0xe61bbf78; \
	STEP11; STEP8; STEP12; STEP8; ADD R7->16,R3

TEXT ·buildSignsARM(SB),NOSPLIT,$0-12
	MOVW $w+0(FP),R3
	MOVM.IA (R3),[R0-R1]
	MOVW $4,R2
	MOVW $0,R3
build32:
	WIDTH6; WIDTH6; WIDTH5; WIDTH5; WIDTH5; WIDTH5
	SUB.S $1,R2
	BNE build32
	MOVW R3,ret+8(FP)
	RET

#define KEYS56 MOVBU.P 1(R1),R5; MOVBU.P 1(R1),R6
#define KEYS78 MOVBU.P 1(R1),R7; MOVBU.P 1(R1),R8
#define SUM56 ADD R5,R9; ADD R6,R9
#define START56 ADD R5,R6,R9
#define GET56 WORD $0xe19250f5; WORD $0xe19260f6
#define GET78 WORD $0xe19270f7; WORD $0xe19280f8
#define BANKS(enter,move) \
	KEYS56; GET56; ADD $256,R2; KEYS78; enter; \
	GET78; KEYS56; ADD R7,R9; ADD R8,R9; \
	GET56; move; SUM56
#define ADVANCE ADD $256,R2
#define REWIND SUB $1792,R2

TEXT ·scanSignsARM(SB),NOSPLIT,$0-20
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R4]
signRow:
	BANKS(START56,ADVANCE)
	BANKS(SUM56,ADVANCE)
	BANKS(SUM56,ADVANCE)
	BANKS(SUM56,REWIND)
	WORD $0xe0649089 // RSB R9,R4,R9,LSL #1: 2*selected - total
	MOVW.P R9,4(R0)
	SUB.S $1,R3
	BNE signRow
	RET
