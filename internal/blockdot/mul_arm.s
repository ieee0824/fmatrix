//go:build arm.6 && !purego

#include "textflag.h"

// ARM1176JZF-S. SMLAD R5,R12,Rn,R5 takes the two signed products
// of the halfword lanes and adds both to R5. Go's ARM assembler does
// not have mnemonics for these encodings. Build the same 8-term group
// on both paths with one load-multiple of four right words.
#define MAC6 WORD $0xe705561c
#define MAC7 WORD $0xe705571c
#define MAC8 WORD $0xe705581c
#define MAC9 WORD $0xe705591c

#define FOUR(off) \
	MOVW off(R0), R11; \
	MOVM.IA.W (R2), [R6-R9]; \
	AND R11, R14, R12; \
	MAC6; \
	AND R11>>4, R14, R12; \
	MAC7; \
	AND R11>>8, R14, R12; \
	MAC8; \
	AND R11>>12, R14, R12; \
	MAC9

#define TERMS \
	FOUR(0); FOUR(4); FOUR(8); FOUR(12); \
	FOUR(16); FOUR(20); FOUR(24); FOUR(28)

// A nonempty stack frame saves LR, freeing R14 for the lane mask.
// The payload and metadata steps are byte counts. SMLABB multiplies
// the signed low halfwords (origin and vector sum), ignoring the tag.
#define INIT \
	MOVW a+0(FP), R0; \
	MOVW meta+4(FP), R1; \
	MOVW right+8(FP), R2; \
	MOVW sums+12(FP), R3; \
	MOVW blocks+16(FP), R4; \
	MOVW $0, R5; \
	MOVW $0x000f000f, R14

#define ORIGIN \
	MOVW (R1), R11; \
	MOVW.P 4(R3), R12; \
	WORD $0xe1055c8b

#define ADVANCE(label) \
	MOVW dx+20(FP), R11; \
	MOVW dm+24(FP), R12; \
	ADD R11, R0; \
	ADD R12, R1; \
	SUB.S $1, R4; \
	BNE label; \
	MOVW R5, ret+28(FP); \
	RET

TEXT ·row4(SB),NOSPLIT,$4-32
	INIT
all:
	ORIGIN
	TERMS
	ADVANCE(all)

TEXT ·rowSkip(SB),NOSPLIT,$4-32
	INIT
selectblock:
	ORIGIN
	TST $65536, R11
	BEQ flat
	TERMS
next:
	ADVANCE(selectblock)
flat:
	ADD $128, R2
	B next

// The byte control loads the same four right words and two left words.
// SXTB16 with rotations 0 and 8 extracts the two signed byte pairs.
#define EIGHT \
	MOVM.IA.W (R0), [R4,R11]; \
	MOVM.IA.W (R2), [R6-R9]; \
	WORD $0xe68fc074; \
	MAC6; \
	WORD $0xe68fc474; \
	MAC7; \
	WORD $0xe68fc07b; \
	MAC8; \
	WORD $0xe68fc47b; \
	MAC9

TEXT ·row8(SB),NOSPLIT|NOFRAME,$0-16
	MOVW a+0(FP), R0
	MOVW right+4(FP), R2
	MOVW blocks+8(FP), R3
	MOVW $0, R5
bytes:
	EIGHT; EIGHT; EIGHT; EIGHT
	EIGHT; EIGHT; EIGHT; EIGHT
	SUB.S $1, R3
	BNE bytes
	MOVW R5, ret+12(FP)
	RET

// Two counted streams. A nonzero constant has a tag but no payload.
// R6 indexes both the array of sums and the 128-byte vector blocks.
#define APPLYTAG \
	MOVW.P 4(R1), R11; \
	MOVW R11>>16, R6; \
	MOVW R6<<2(R3), R12; \
	WORD $0xe1055c8b

TEXT ·rowIndex(SB),NOSPLIT,$4-20
	MOVW a+0(FP), R0
	MOVW tags+4(FP), R1
	MOVW sums+12(FP), R3
	MOVW.P 4(R1), R4
	MOVW $0, R5
	MOVW R4<<16, R7
	MOVW R7>>16, R7
	CMP $0, R7
	BEQ testlive
constant:
	APPLYTAG
	SUB.S $1, R7
	BNE constant
testlive:
	MOVW R4>>16, R4
	CMP $0, R4
	BEQ finish
	MOVW $0x000f000f, R14
live:
	APPLYTAG
	MOVW right+8(FP), R7
	ADD R6<<7, R7, R2
	TERMS
	ADD $32, R0
	SUB.S $1, R4
	BNE live
finish:
	MOVW R5, ret+16(FP)
	RET
