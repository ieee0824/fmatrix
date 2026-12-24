//go:build arm.6 && !purego

#include "textflag.h"

// Four full pairs. Load signed bytes x[index], then PKHBT packs
// the first byte's sign-extended low half with its partner << 16.
TEXT ·gatherPairs(SB),NOSPLIT|NOFRAME,$0-16
	MOVW x+0(FP), R0
	MOVW pairs+4(FP), R1
	MOVW dst+8(FP), R2
	MOVW n+12(FP), R3
again:
	MOVM.IA.W (R1), [R4-R9,R11,R12]
	WORD $0xe19040d4
	WORD $0xe19050d5
	WORD $0xe19060d6
	WORD $0xe19070d7
	WORD $0xe19080d8
	WORD $0xe19090d9
	WORD $0xe190b0db
	WORD $0xe190c0dc
	WORD $0xe6844815
	WORD $0xe6866817
	WORD $0xe6888819
	WORD $0xe68bb81c
	MOVM.IA.W [R4,R6,R8,R11], (R2)
	SUB.S $1, R3
	BNE again
	RET

// Two unsigned byte loads leave the weight bit patterns unmodified.
// Form and store a record only if at least one coefficient is nonzero.
#define SEND(lo,hi) \
	ORR.S hi<<8, lo; \
	ORR.NE R14<<18, lo; \
	MOVW.NE.P lo, 4(R2); \
	ADD $1, R14

TEXT ·emitPairs(SB),NOSPLIT,$4-24
	MOVW dst+0(FP), R2
	MOVW row+4(FP), R0
	MOVW pairs+8(FP), R1
	MOVW n+12(FP), R3
	MOVW offset+16(FP), R14
emit:
	// LDRB rx,[r0,rx] for each column index, with no shift.
	MOVM.IA.W (R1), [R4-R9,R11,R12]
	WORD $0xe7d04004
	WORD $0xe7d05005
	WORD $0xe7d06006
	WORD $0xe7d07007
	WORD $0xe7d08008
	WORD $0xe7d09009
	WORD $0xe7d0b00b
	WORD $0xe7d0c00c
	SEND(R4,R5)
	SEND(R6,R7)
	SEND(R8,R9)
	SEND(R11,R12)
	SUB.S $1, R3
	BNE emit
	MOVW dst+0(FP), R0
	SUB R0, R2
	MOVW R2>>2, R2
	MOVW R2, ret+20(FP)
	RET
