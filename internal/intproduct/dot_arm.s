//go:build arm.6 && !purego

#include "textflag.h"

// Signed 32-bit inputs, exact modulo 2^64. Go's MULAL is A32 SMLAL.
// Keep R10 intact (g); R14 is saved by the function prologue.
#define FOUR \
	MOVM.IA.W (R0), [R5-R8]; \
	MOVM.IA.W (R1), [R9,R11,R12,R14]; \
	MULAL R5, R9, (R4,R3); \
	MULAL R6, R11, (R4,R3); \
	MULAL R7, R12, (R4,R3); \
	MULAL R8, R14, (R4,R3)

TEXT ·wideDot(SB),NOSPLIT,$4-20
	MOVW a+0(FP), R0
	MOVW b+4(FP), R1
	MOVW n+8(FP), R2
	MOVW $0, R3
	MOVW $0, R4
	SUB.S $16, R2
	BLT tail
groups:
	FOUR
	FOUR
	FOUR
	FOUR
	SUB.S $16, R2
	BGE groups
tail:
	ADD.S $16, R2
	BEQ done
single:
	MOVW.P 4(R0), R5
	MOVW.P 4(R1), R6
	MULAL R5, R6, (R4,R3)
	SUB.S $1, R2
	BNE single
done:
	MOVW R3, ret_lo+12(FP)
	MOVW R4, ret_hi+16(FP)
	RET
