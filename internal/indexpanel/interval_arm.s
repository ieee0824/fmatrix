//go:build arm.6 && armprobe && intervalprobe && !purego

#include "textflag.h"

// SXTB16, SXTB16 ROR #8, SXTAB16, SXTAB16 ROR #8.
#define EMIT(step) \
	MOVW.P step(R4), R5; MOVW.P step(R3), R6; \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476; \
	MOVM.IA.W [R8,R9], (R0)
TEXT ·overlapFill(SB),NOSPLIT,$0-17
	MOVW out+0(FP), R0
	MOVW ext+4(FP), R1
	MOVW starts+8(FP), R2
	MOVW count+12(FP), R12
interval:
	MOVHU.P 2(R2), R5
	AND $127, R5, R6
	ADD R6<<2, R1, R4
	MOVW R5>>14, R7
	MOVW R5>>7, R6
	AND $127, R6
	ADD R6<<2, R1, R3
	EMIT(4)
	EMIT(4)
	EMIT(4)
	EMIT(4)
	SUB $24, R0
	ADD R7<<3, R0
	SUB.S $1, R12
	BNE interval
	MOVBU last+16(FP), R5
	CMP $0, R5
	BEQ done
	ADD $228, R1, R3
	MOVW R1, R4
	MOVW $16, R7
even:
	EMIT(8)
	EMIT(8)
	EMIT(8)
	EMIT(8)
	SUB.S $1, R7
	BNE even
done:
	RET
