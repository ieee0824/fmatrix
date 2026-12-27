//go:build arm.6 && armprobe && fragmentprobe && !purego

#include "textflag.h"

#define EMIT(step) \
	MOVW.P step(R4), R5; MOVW.P step(R3), R6; \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476; \
	MOVM.IA.W [R8,R9], (R0)
TEXT ·fragmentFill(SB),NOSPLIT,$0-21
	MOVW out+0(FP), R0
	MOVW ext+4(FP), R1
	MOVW starts+8(FP), R2
	MOVW count+12(FP), R12
interval:
	MOVHU.P 2(R2), R5
	AND $255, R5, R6
	ADD R6<<2, R1, R4
	MOVW R5>>8, R6
	ADD R6<<2, R1, R3
	MOVW width+16(FP), R7
four:
	EMIT(4)
	EMIT(4)
	EMIT(4)
	EMIT(4)
	SUB.S $4, R7
	BNE four
	SUB.S $1, R12
	BNE interval
	MOVBU last+20(FP), R5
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
