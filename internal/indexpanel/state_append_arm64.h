// Shared by the prefix and reassigned-parent programs. R3 returns bytes consumed.
	ADD $8,R0,R10
column:
	MOVBU.P 1(R2),R8
	MOVBU.P 1(R3),R11
	MOVBU.P 1(R3),R12
	AND $127,R8,R9
	ADD R9<<2,R1,R9
	VLD1R (R9),[V2.S4]
	VSXTL V2.B8,V2.H8
	TBZ $7,R8,positive
	VSUB V2.H4,V0.H4,V2.H4
positive:
	CBZ R11,corrections
split:
	MOVBU.P 1(R3),R13
	FMOVD (R0)(R13<<3),F3
	VADD V2.H4,V3.H4,V3.H4
	FMOVD.P F3,8(R10)
	SUBS $1,R11
	BNE split
corrections:
	CBZ R12,done
change:
	MOVBU.P 1(R3),R13
	FMOVD (R0)(R13<<3),F3
	VADD V2.H4,V3.H4,V3.H4
	FMOVD F3,(R0)(R13<<3)
	SUBS $1,R12
	BNE change
done:
	CMP R2,R7
	BNE column
	SUB R5,R3,R3
