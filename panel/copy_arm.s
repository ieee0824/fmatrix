//go:build arm.6 && !purego

#include "textflag.h"

// A full right panel can read a word only if all row starts align.
// Partial panels explicitly read their width and store a padded word.
#define READ2 \
	MOVBU (R1), R5; \
	MOVBU 1(R1), R6; \
	ORR R6<<8, R5

#define READ3 \
	READ2; \
	MOVBU 2(R1), R6; \
	ORR R6<<16, R5

#define PUT(next) \
	MOVW.P R5, 4(R0); \
	ADD R2, R1; \
	SUB.S $1, R4; \
	BNE next; \
	RET

TEXT ·gatherBytes(SB),NOSPLIT|NOFRAME,$0-20
	MOVW out+0(FP), R0
	MOVW src+4(FP), R1
	MOVW stride+8(FP), R2
	MOVW width+12(FP), R3
	MOVW rows+16(FP), R4
	CMP $2, R3
	BLT one
	BEQ two
	CMP $3, R3
	BEQ three
	ORR R1, R2, R6
	TST $3, R6
	BNE unaligned
full:
	MOVW (R1), R5
	PUT(full)
unaligned:
	READ3
	MOVBU 3(R1), R6
	ORR R6<<24, R5
	PUT(unaligned)
three:
	READ3
	PUT(three)
two:
	READ2
	PUT(two)
one:
	MOVBU (R1), R5
	PUT(one)

// Only the bytes of requested output columns are loaded and written.
#define STEP(next) \
	ADD R2, R0; \
	SUB.S $1, R4; \
	BNE next; \
	RET

TEXT ·scatterWords(SB),NOSPLIT|NOFRAME,$0-20
	MOVW dst+0(FP), R0
	MOVW src+4(FP), R1
	MOVW step+8(FP), R2
	MOVW width+12(FP), R3
	MOVW rows+16(FP), R4
	CMP $2, R3
	BLT one
	BEQ two
	CMP $3, R3
	BEQ three
full:
	MOVM.IA.W (R1), [R5-R8]
	MOVM.IA [R5-R8], (R0)
	STEP(full)
three:
	MOVM.IA (R1), [R5-R7]
	ADD $16, R1
	MOVM.IA [R5-R7], (R0)
	STEP(three)
two:
	MOVM.IA (R1), [R5-R6]
	ADD $16, R1
	MOVM.IA [R5-R6], (R0)
	STEP(two)
one:
	MOVW.P 16(R1), R5
	MOVW R5, (R0)
	STEP(one)
