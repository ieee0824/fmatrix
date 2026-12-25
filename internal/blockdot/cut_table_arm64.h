// Four int16 sums per support. R0=B, R2=sizes, R3=positions, R6=work, R7=count.
	MOVD R6, R9
	CBZ R7, apply
build:
	MOVHU.P 2(R3), R12
	MOVHU.P 2(R2), R11
	FMOVS (R0)(R12<<2), F24
	SUBS $1, R11
	WORD $0x0f08a701 // SXTL V1.8H, V24.8B
	BEQ save
	SUBS $2, R11
	BLT tail
pair:
	MOVHU 2(R3), R13
	MOVHU.P 4(R3), R12
	FMOVS (R0)(R12<<2), F24
	FMOVS (R0)(R13<<2), F25
	SUBS $2, R11
	WORD $0x0e381021 // SADDW V1.8H, V1.8H, V24.8B
	WORD $0x0e391021 // SADDW V1.8H, V1.8H, V25.8B
	BGE pair
tail:
	TBZ $0, R11, save
	MOVHU.P 2(R3), R12
	FMOVS (R0)(R12<<2), F24
	WORD $0x0e381021
save:
	FMOVD.P F1, 8(R9)
	SUBS $1, R7
	BNE build
