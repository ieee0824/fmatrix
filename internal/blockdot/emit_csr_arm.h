// Instantiated for the original format and the four-column byte offsets.
TEXT EMITTER(SB),NOSPLIT|NOFRAME,$0-16
	MOVW src+4(FP), R0
	MOVW dst+0(FP), R1
	MOVW groups+8(FP), R2
	MOVW $0, R3
emit:
	EMIT
	EMIT
	EMIT
	EMIT
	EMIT
	EMIT
	EMIT
	EMIT
	SUB.S $1, R2
	BNE emit
	MOVW dst+0(FP), R0
	SUB R0, R1
	MOVW R1>>2, R1
	MOVW R1, ret+12(FP)
	RET
