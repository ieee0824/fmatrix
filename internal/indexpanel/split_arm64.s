//go:build !armprobe && !purego

#include "textflag.h"

// A mixed triple in the split block uses either all 55 YY pairs
// with an X column or all 45 XX pairs with a Y column.
TEXT ·splitStrip(SB),NOSPLIT,$0-40
	MOVD out+0(FP),R0
	MOVD pairs+8(FP),R1
	MOVD other+16(FP),R2
	MOVD width+24(FP),R3
	MOVD rows+32(FP),R4
strip:
	VLD1R.P 4(R2),[V0.S4]
	VSXTL V0.B8,V0.H8
	MOVD R1,R6
	SUB $4,R3,R7
four:
	VLD1.P 32(R6),[V1.H8,V2.H8]
	VADD V0.H8,V1.H8,V3.H8
	VADD V0.H8,V2.H8,V4.H8
	VST1.P [V3.H8,V4.H8],32(R0)
	SUBS $4,R7
	BGE four
	TBZ $1,R3,last
	VLD1.P 16(R6),[V1.H8]
	VADD V0.H8,V1.H8,V3.H8
	VST1.P [V3.H8],16(R0)
last:
	FMOVD (R6),F1
	VADD V0.H4,V1.H4,V3.H4
	FMOVD.P F3,8(R0)
	SUBS $1,R4
	BNE strip
	RET

// Two overlapping loads cover exactly 11 bytes. In both registers
// a 24-bit bundle is in the top bits. No data-dependent branch.
#define BUNDLE(word,left,right) \
	LSR $52,word,R8; UBFX $40,word,$12,R9; \
	UBFX $47,word,$14,R10; UBFX $40,word,$7,R11; \
	CMP $3584,R8; ADD R6,R8; ADD R6,R9; ADD R7,R11; \
	CSEL HS,R10,R8,R8; CSEL HS,R11,R9,R9; \
	FMOVD (R2)(R8<<3),left; FMOVD (R2)(R9<<3),right

TEXT ·sevenCompact(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD single+32(FP),R7
	MOVD $4200,R6
	ADD $33600,R2,R16
next:
	MOVD 3(R1),R5
	MOVD.P 11(R1),R4
	AND $16383,R4,R8
	UBFX $14,R4,$14,R9
	UBFX $28,R4,$12,R10
	FMOVD (R2)(R8<<3),F0
	FMOVD (R2)(R9<<3),F1
	FMOVD (R16)(R10<<3),F2
	BUNDLE(R4,F3,F4)
	BUNDLE(R5,F5,F6)
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V5.H4,V4.H4,V4.H4
	VADD V2.H4,V0.H4,V0.H4
	VADD V6.H4,V4.H4,V4.H4
	WORD $0x0e640000
	VST1.P [V0.S4],16(R0)
	SUBS $1,R3
	BNE next
	RET
