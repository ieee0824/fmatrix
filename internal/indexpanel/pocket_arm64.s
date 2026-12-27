//go:build arm64 && !purego && (!armprobe || paintprobe)

#include "textflag.h"

// Four 12-bit rows. Two overlapping 32-bit loads cover exactly six
// bytes, including at the end of a page. Every sum starts with SADDL
// on the low bytes of the operands, followed by SADDW for a color.
TEXT ·pocketRowsAsm(SB),NOSPLIT,$0-64
	MOVD dst+0(FP), R0
	MOVD code+8(FP), R1
	MOVD side+16(FP), R2
	MOVD left+24(FP), R3
	MOVD right+32(FP), R4
	MOVD last+40(FP), R5
	MOVD blocks+48(FP), R6
	MOVD width+56(FP), R13
	ADD $4, R5
again:
	MOVWU (R1), R7
	MOVWU 2(R1), R8
	ADD $6, R1
	UBFX $0, R7, $6, R9
	UBFX $6, R7, $6, R10
	FMOVS (R3)(R9<<2), F0
	CMP $56, R10
	BHS color0
	FMOVS (R4)(R10<<2), F4
	WORD $0x0e240000
next0:
	UBFX $12, R7, $6, R9
	UBFX $18, R7, $6, R10
	FMOVS (R3)(R9<<2), F1
	CMP $56, R10
	BHS color1
	FMOVS (R4)(R10<<2), F5
	WORD $0x0e250021
next1:
	UBFX $8, R8, $6, R9
	UBFX $14, R8, $6, R10
	FMOVS (R3)(R9<<2), F2
	CMP $56, R10
	BHS color2
	FMOVS (R4)(R10<<2), F6
	WORD $0x0e260042
next2:
	UBFX $20, R8, $6, R9
	UBFX $26, R8, $6, R10
	FMOVS (R3)(R9<<2), F3
	CMP $56, R10
	BHS color3
	FMOVS (R4)(R10<<2), F7
	WORD $0x0e270063
next3:
	VSXTL V0.H4, V0.S4
	VSXTL V1.H4, V1.S4
	VSXTL V2.H4, V2.S4
	VSXTL V3.H4, V3.S4
	FSTPQ.P (F0,F1), 32(R0)
	FSTPQ.P (F2,F3), 32(R0)
	SUBS $1, R6
	BNE again
	RET

// R11 packs the right column and two low color bits. R10 keeps bit 2.
color0:
	UBFX $0, R7, $8, R11
	CMP $64, R13
	BNE narrow0
side0:
	MOVBU (R2)(R11), R11
	AND $4, R10
	AND $63, R11, R12
	ORR R11>>6, R10, R10
	FMOVS (R4)(R12<<2), F4
	FMOVS (R5)(R10<<2), F8
	WORD $0x0e240000
	WORD $0x0e281000
	B next0
color1:
	UBFX $12, R7, $8, R11
	CMP $64, R13
	BNE narrow1
side1:
	MOVBU (R2)(R11), R11
	AND $4, R10
	AND $63, R11, R12
	ORR R11>>6, R10, R10
	FMOVS (R4)(R12<<2), F5
	FMOVS (R5)(R10<<2), F9
	WORD $0x0e250021
	WORD $0x0e291021
	B next1
color2:
	UBFX $8, R8, $8, R11
	CMP $64, R13
	BNE narrow2
side2:
	MOVBU (R2)(R11), R11
	AND $4, R10
	AND $63, R11, R12
	ORR R11>>6, R10, R10
	FMOVS (R4)(R12<<2), F6
	FMOVS (R5)(R10<<2), F10
	WORD $0x0e260042
	WORD $0x0e2a1042
	B next2
color3:
	UBFX $20, R8, $8, R11
	CMP $64, R13
	BNE narrow3
side3:
	MOVBU (R2)(R11), R11
	AND $4, R10
	AND $63, R11, R12
	ORR R11>>6, R10, R10
	FMOVS (R4)(R12<<2), F7
	FMOVS (R5)(R10<<2), F11
	WORD $0x0e270063
	WORD $0x0e2b1063
	B next3
narrow0:
	AND $3, R10, R11
	MADD R13, R9, R11, R11
	B side0
narrow1:
	AND $3, R10, R11
	MADD R13, R9, R11, R11
	B side1
narrow2:
	AND $3, R10, R11
	MADD R13, R9, R11, R11
	B side2
narrow3:
	AND $3, R10, R11
	MADD R13, R9, R11, R11
	B side3
