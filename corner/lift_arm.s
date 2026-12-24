//go:build arm.6 && !purego

#include "textflag.h"

// Decode ordinary residues r in [-bias, 2^32-1-bias]. The high
// word is -1 exactly when r > cut, with cut = 2^32-1-bias.
// R7:R8 hold the row prefix (low word first). The vertical sum
// overwrites neither of them. ARM Go stores the low word first.
#define ROW_END(label) \
	MOVM.IA.W (R1), [R11,R12]; \
	ADD.S R7, R11; \
	ADC R8, R12; \
	MOVM.IA.W [R11,R12], (R0); \
	SUB.S $1, R3; \
	BNE label; \
	RET

TEXT ·liftRow(SB),NOSPLIT|NOFRAME,$0-20
	MOVW dst+0(FP), R0
	MOVW prev+4(FP), R1
	MOVW z+8(FP), R2
	MOVW n+12(FP), R3
	MOVW cut+16(FP), R4
	MOVW $0,R7
	MOVW $0,R8

#define LIFT_WORD(label) \
	MOVW.P 4(R2),R9; \
	CMP R9,R4; \
	SBC R11,R11,R11; \
	ADD.S R9,R7; \
	ADC R11,R8; \
	ROW_END(label)
wordlift:
	LIFT_WORD(wordlift)

// The incoming horizontal prefix is independent of the vertical
// boundary. prev may be dst: ROW_END reads the old cell before writing.
TEXT ·liftPart(SB),NOSPLIT|NOFRAME,$0-28
	MOVW dst+0(FP), R0
	MOVW prev+4(FP), R1
	MOVW z+8(FP), R2
	MOVW n+12(FP), R3
	MOVW cut+16(FP), R4
	MOVW initial_lo+20(FP), R7
	MOVW initial_hi+24(FP), R8
partlift:
	LIFT_WORD(partlift)

// For width 16 use UXTH R9,R9 after adding the bias.
// For width 32, the preparation certificate admits ordinary signed
// interpretation. Each SMLAL combines rescaling and a 64-bit add.
#define LOW_WORD \
	ADD R4,R9; \
	WORD $0xe6ff9079; \
	SUB R4,R9

#define COLUMN_SCALE \
	MOVBU.P 1(R6),R11; \
	MOVW R5<<R11,R11

TEXT ·liftSignedRow(SB),NOSPLIT|NOFRAME,$0-32
	MOVW dst+0(FP),R0
	MOVW prev+4(FP),R1
	MOVW z+8(FP),R2
	MOVW n+12(FP),R3
	MOVW bias+16(FP),R4
	MOVW factor+20(FP),R5
	MOVW cols+24(FP),R6
	MOVW bits+28(FP),R9
	MOVW $0,R7
	MOVW $0,R8
	CMP $0,R6
	BEQ fixed
	CMP $16,R9
	BEQ varying16
varying32:
	MOVW.P 4(R2),R9
	COLUMN_SCALE
	MULAL R9,R11,(R8,R7)
	ROW_END(varying32)
varying16:
	MOVW.P 4(R2),R9
	LOW_WORD
	COLUMN_SCALE
	MULAL R9,R11,(R8,R7)
	ROW_END(varying16)

fixed:
	CMP $16,R9
	BEQ fixed16
fixed32:
	MOVW.P 4(R2),R9
	MULAL R9,R5,(R8,R7)
	ROW_END(fixed32)
fixed16:
	MOVW.P 4(R2),R9
	LOW_WORD
	MULAL R9,R5,(R8,R7)
	ROW_END(fixed16)
