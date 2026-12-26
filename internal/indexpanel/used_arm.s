//go:build arm.6 && armprobe && usedprobe && !purego

#include "textflag.h"

// Two LDRD instructions and two SADD16 for four output components.
TEXT ·usedJoin(SB),NOSPLIT,$0-20
	MOVW dst+0(FP), R0
	MOVW offsets+4(FP), R1
	MOVW a+8(FP), R2
	MOVW b+12(FP), R3
	MOVW n+16(FP), R4
join:
	MOVHU.P 2(R1), R5
	AND $255, R5, R6
	MOVW R5>>8, R5
	WORD $0xe18280d6
	WORD $0xe18360d5
	WORD $0xe6188f16
	WORD $0xe6199f17
	MOVM.IA.W [R8,R9], (R0)
	SUB.S $1, R4
	BNE join
	RET
