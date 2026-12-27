//go:build !armprobe && !purego

#include "textflag.h"

// Sign-extend the singletons into the same table as pairs and triples.
TEXT ·tripleSingles(SB),NOSPLIT,$0-16
	MOVD out+0(FP),R0
	MOVD b+8(FP),R1
	MOVD $16,R2
single:
	VLD1.P 32(R1),[V0.B16,V1.B16]
	VSXTL V0.B8,V2.H8
	VSXTL2 V0.B16,V3.H8
	VSXTL V1.B8,V4.H8
	VSXTL2 V1.B16,V5.H8
	VST1.P [V2.H8,V3.H8,V4.H8,V5.H8],64(R0)
	SUBS $1,R2
	BNE single
	RET

// For z = 2,...,n-1, broadcast B[z] and add it to the first
// z*(z-1)/2 entries of the already computed pair triangle.
TEXT ·tripleBlock(SB),NOSPLIT,$0-32
	MOVD out+0(FP),R0
	MOVD pairs+8(FP),R1
	MOVD fromZ2+16(FP),R2
	MOVD n+24(FP),R3
	MOVD $2,R4
	MOVD $1,R5
block:
	VLD1R.P 4(R2),[V0.S4]
	VSXTL V0.B8,V0.H8
	MOVD R1,R6
	SUBS $4,R5,R7
	BLT rest
four:
	VLD1.P 32(R6),[V1.H8,V2.H8]
	VADD V0.H8,V1.H8,V3.H8
	VADD V0.H8,V2.H8,V4.H8
	VST1.P [V3.H8,V4.H8],32(R0)
	SUBS $4,R7
	BGE four
rest:
	TBZ $1,R5,maybeOne
	VLD1.P 16(R6),[V1.H8]
	VADD V0.H8,V1.H8,V3.H8
	VST1.P [V3.H8],16(R0)
maybeOne:
	TBZ $0,R5,advance
	FMOVD (R6),F1
	VADD V0.H4,V1.H4,V3.H4
	FMOVD.P F3,8(R0)
advance:
	ADD R4,R5
	ADD $1,R4
	CMP R3,R4
	BLT block
	RET

// Two loads covering exactly 12 bytes per row, as in adjacentRows.
// Four reads from base R2 and the rest from shifted base R16.
// The last SADDL converts the results to signed words.
#define FIRST4 \
	FMOVD (R2)(R8<<3),F0; FMOVD (R2)(R9<<3),F1; \
	FMOVD (R2)(R10<<3),F2; FMOVD (R2)(R11<<3),F3
#define NEXT3 \
	FMOVD (R16)(R8<<3),F4; FMOVD (R16)(R9<<3),F5; \
	FMOVD (R16)(R10<<3),F6
#define ADD4 \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; \
	VADD V2.H4,V0.H4,V0.H4; VADD V5.H4,V4.H4,V4.H4
#define OUT \
	VADD V6.H4,V4.H4,V4.H4; WORD $0x0e640000; VST1.P [V0.S4],16(R0)
#define EIGHT(lo,hi) \
	UBFX $0,lo,$12,R8; UBFX $12,lo,$12,R9; UBFX $24,lo,$12,R10; UBFX $36,lo,$12,R11; FIRST4; \
	UBFX $16,hi,$12,R8; UBFX $28,hi,$12,R9; UBFX $40,hi,$12,R10; LSR $52,hi,R11; NEXT3; \
	FMOVD (R16)(R11<<3),F7; ADD4; VADD V7.H4,V6.H4,V6.H4; OUT
#define SEVEN(lo,hi) \
	UBFX $0,lo,$14,R8; UBFX $14,lo,$14,R9; UBFX $32,lo,$13,R10; UBFX $45,lo,$13,R11; FIRST4; \
	UBFX $26,hi,$12,R8; UBFX $38,hi,$13,R9; LSR $51,hi,R10; NEXT3; ADD4; OUT
#define LOAD2 \
	MOVD 4(R1),R5; MOVD 12(R1),R6; MOVD 16(R1),R7; MOVD.P 24(R1),R4

TEXT ·tripleEight(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	ADD $10912,R2,R16 // 1364 * 8
	LSR $1,R3,R17
	CBZ R17,tail8
pairs8:
	LOAD2
	EIGHT(R4,R5)
	EIGHT(R6,R7)
	SUBS $1,R17
	BNE pairs8
tail8:
	TBZ $0,R3,done8
	MOVD (R1),R4
	MOVD 4(R1),R5
	EIGHT(R4,R5)
done8:
	RET

TEXT ·tripleSeven(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	ADD $33600,R2,R16 // 4200 * 8
	LSR $1,R3,R17
	CBZ R17,tail7
pairs7:
	LOAD2
	SEVEN(R4,R5)
	SEVEN(R6,R7)
	SUBS $1,R17
	BNE pairs7
tail7:
	TBZ $0,R3,done7
	MOVD (R1),R4
	MOVD 4(R1),R5
	SEVEN(R4,R5)
done7:
	RET
