//go:build arm.6 && armprobe && bandprobe && !purego

#include "textflag.h"

// Emit only selected distances 1..56. The last 64 entries use even starts.
// Match quotaFill's interleaved halfwords so adjacentRows can sum them.
#define EMIT(step) \
	MOVW.P step(R4), R5; MOVW.P step(R3), R6; \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476; \
	MOVM.IA.W [R8,R9], (R0)

TEXT ·bandFill(SB),NOSPLIT,$0-16
	MOVW out+0(FP), R0
	MOVW ext+4(FP), R1
	MOVW distances+8(FP), R2
	MOVW count+12(FP), R12
band:
	MOVBU.P 1(R2), R5
	ADD R5<<2, R1, R3
	CMP $57, R5
	BEQ last
	MOVW R1, R4
	MOVW $32, R7
four:
	EMIT(4)
	EMIT(4)
	EMIT(4)
	EMIT(4)
	SUB.S $1, R7
	BNE four
	SUB.S $1, R12
	BNE band
	RET
last:
	MOVW R1, R4
	MOVW $16, R7
even:
	EMIT(8)
	EMIT(8)
	EMIT(8)
	EMIT(8)
	SUB.S $1, R7
	BNE even
	RET
