//go:build arm.6 && !purego

#include "textflag.h"

// This builder shares tritone's table layout. Its machine words are
// checked against the independent 128-variable symbolic audit.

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

TEXT ·buildARM(SB),NOSPLIT,$4-8
	MOVW $w+0(FP),R3
	MOVM.IA (R3),[R0-R1]
	MOVW $8,R2
	MOVW $0,R3
build8:
	EIGHT; EIGHT
	SUB.S $1,R2
	BNE build8
	RET

// R0=output, R1=low end of left, R2=table+56, R3=B, R4=high end
// of left, R5=remaining rows, R6=header or a dense word, R7..9=data,
// R11,R12=offset masks and R14=sum. Save LR on entry and preserve g.
// Headers and column IDs are private products of Pack, never wire input.
#define NEG MOVBU.W -1(R4),R7; WORD $0xe19370d7; SUB R7,R14
#define POS MOVBU.W -1(R4),R7; WORD $0xe19370d7; ADD R7,R14
#define TWO(op) op; op
#define FOUR(op) TWO(op); TWO(op)
#define EIGHTOPS(op) FOUR(op); FOUR(op)
#define THIRTY(op) EIGHTOPS(op); EIGHTOPS(op); EIGHTOPS(op); FOUR(op); TWO(op)
#define PAD WORD $0xe1a00000

TEXT ·scanARM(SB),NOSPLIT,$4-24
	MOVW $dst+0(FP),R6
	MOVM.IA (R6),[R0-R5]
	ADD R1,R4
	ADD $56,R2
	MOVW $62,R11
	MOVW $126,R12
row:
	MOVBU.W -1(R4),R6
	SUB.S $160,R6
	BLO longer
	MOVW $0,R14
	WORD $0xe08ff106 // ADD PC,PC,R6,LSL #2
	PAD
	THIRTY(NEG)
	MOVBU.W -1(R4),R6
	WORD $0xe08ff106
	PAD
	THIRTY(POS)
out:
	MOVW.P R14,4(R0)
	SUB.S $1,R5
	BNE row
	RET

// Each 16-column bank occupies 256 bytes. All selected offsets are even.
// Up to six 3-instruction slots per bank. R6 holds two counts.
#define PART MOVBU.W -1(R4),R8; WORD $0xe19280f8; ADD R8,R14
#define SLOTS ADD R7<<1,R7; WORD $0xe08ff107; PAD; FOUR(PART); TWO(PART)
#define BANKS AND $7,R6,R7; SLOTS; ADD $256,R2; MOVW R6>>4,R7; SLOTS
#define NEXTBANK ADD $256,R2; MOVBU.W -1(R4),R6; BANKS
longer:
	ADD $152,R6
	CMP $102,R6
	BHI dense
	MOVW $0,R14
	SUB $56,R2
	BANKS
	NEXTBANK; NEXTBANK; NEXTBANK
	SUB $1792,R2
	ADD $56,R2
	B out

// A dense row starts with four high-end bytes. Read the remaining seven
// words from the aligned low end. For each field, the first base offset
// is subtracted and the next two are added.
#define BYTE MOVBU.W -1(R4),R7; ORR R6<<8,R7,R6
#define LOOK(a,b,c) \
	AND a,R11,R7; AND b,R11,R8; WORD $0xe11270f7; \
	AND c,R12,R9; WORD $0xe19280f8; WORD $0xe19290f9
#define LOW LOOK(R6<<1,R6>>4,R6>>9)
#define HIGH LOOK(R6>>15,R6>>20,R6>>25)
#define SUM ADD R7,R14; ADD R8,R14; ADD R9,R14
#define STEP ADD $128,R2
#define READ MOVW.P 4(R1),R6
#define MORE READ; LOW; STEP; SUM; HIGH; STEP; SUM
dense:
	ADD $8,R6
	BYTE; BYTE; BYTE
	LOW; STEP; ADD R8,R7,R14; ADD R9,R14
	HIGH; STEP; SUM
	MORE; MORE; MORE; MORE; MORE; MORE
	READ; LOW; STEP; SUM
	HIGH; SUB $1920,R2; SUM
	B out
