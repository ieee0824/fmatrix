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
