// Instantiated for the original format and the four-column byte offsets.
TEXT EMITTER(SB),NOSPLIT,$4-24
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
