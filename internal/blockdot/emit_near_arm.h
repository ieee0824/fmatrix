// Instantiated for the original format and the four-column byte offsets.
TEXT EMITTER(SB),NOSPLIT|NOFRAME,$0-20
	MOVW src+4(FP), R0
	MOVW n+8(FP), R1
	MOVW radius+12(FP), R2
	MOVW $-1, R3
	MOVW R1, R4
	MOVW dst+0(FP), R8
sendword:
	MOVW.P 4(R0), R5
	CMP $0, R5
	BEQ sendnext
	CLOSE($0,hit0,send1)
hit0:
	MATCH
send1:
	MOVW R5>>8, R5
	CLOSE($1,hit1,send2)
hit1:
	MATCH
send2:
	MOVW R5>>8, R5
	CLOSE($2,hit2,send3)
hit2:
	MATCH
send3:
	MOVW R5>>8, R5
	CLOSE($3,hit3,sendnext)
hit3:
	MATCH
sendnext:
	SUB.S $4, R1
	BNE sendword
	MOVW dst+0(FP), R0
	SUB R0, R8
	MOVW R8>>2, R8
	MOVW R8, ret+16(FP)
	RET
