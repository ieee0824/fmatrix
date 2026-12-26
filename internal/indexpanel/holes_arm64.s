//go:build !armprobe && !purego

#include "textflag.h"
#include "digits_arm64.h"

// One packed recipe gives three 5-bit indices. Index 31 is always zero.
TEXT ·holeTable(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD keys+8(FP),R1
	MOVD delta+16(FP),R2
	MOVD n+24(FP),R3
	FMOVD seed+32(FP),F0
fill:
	MOVHU.P 2(R1),R8
	UBFX $10,R8,$5,R9
	UBFX $5,R8,$5,R10
	UBFX $0,R8,$5,R11
	FMOVD (R2)(R9<<3),F1
	FMOVD (R2)(R10<<3),F2
	FMOVD (R2)(R11<<3),F3
	VADD V0.H4,V1.H4,V1.H4
	VADD V2.H4,V3.H4,V3.H4
	VADD V1.H4,V3.H4,V3.H4
	FMOVD.P F3,8(R0)
	SUBS $1,R3
	BNE fill
	RET

// D(S)=K-2 sum_(j in S) X_j. Each sum of two records is even,
// so signed halving produces all four final values without rounding.
#define TWO(bits) \
	UBFX $0,R8,$bits,R9; \
	UBFX $bits,R8,$bits,R10; \
	UBFX $(2*bits),R8,$bits,R11; \
	UBFX $(3*bits),R8,$bits,R12; \
	FMOVD (R2)(R9<<3),F0; \
	FMOVD (R4)(R10<<3),F1; \
	FMOVD (R2)(R11<<3),F2; \
	FMOVD (R4)(R12<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; \
	VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; \
	VSXTL V2.H4,V2.S4; \
	FSTPQ.P (F0,F2),32(R0); SUBS $1,R3

TEXT ·holeLanes(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD work+16(FP),R2
	MOVD pairs+24(FP),R3
	MOVD second+32(FP),R4
	MOVD stride+40(FP),R5
	ADD R4<<3,R2,R4
	CMP $2,R5
	BNE wide
narrow:
	MOVWU.P 4(R1),R8
	TWO(8)
	BNE narrow
	RET
wide:
	MOVD.P 6(R1),R8
	TWO(12)
	BNE wide
	RET

#define ONE(bits) \
	GET48(0,bits,R2,R9); GET48(bits,bits,R4,R10); \
	ADD R10>>16,R9,R9; ADD R15,R9,R9; OUTPUT48

TEXT ·holeDigits(SB),NOSPLIT,$0-56
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD work+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD second+32(FP),R4
	MOVD stride+40(FP),R5
	MOVD correction+48(FP),R15
	MOVD $0x800800800800,R16
	ADD R4<<1,R4,R4
	ADD R4<<1,R2,R4
	SUB $2,R4
	CMP $2,R5
	BNE wide
narrow:
	MOVHU.P 2(R1),R8
	ONE(8)
	BNE narrow
	RET
wide:
	MOVWU.P 3(R1),R8
	ONE(12)
	BNE wide
	RET
