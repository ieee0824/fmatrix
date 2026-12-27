//go:build !armprobe && !purego

#include "textflag.h"

// Each pair lives entirely in one 64-bit load. hi/lo are field
// widths, skip is where the high field begins. If lo>skip, the two
// addresses overlap in the input but neither depends on the other.
#define OUTPUT_PAIR \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define JOIN(off,pos,skip,hi,lo) \
	MOVD off(R1),R8; \
	UBFX $(pos+skip),R8,$hi,R9; UBFX $pos,R8,$lo,R10; \
	UBFX $(pos+skip+hi+skip),R8,$hi,R11; UBFX $(pos+skip+hi),R8,$lo,R12; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R4)(R10<<3),F1; \
	FMOVD (R2)(R11<<3),F2; FMOVD (R4)(R12<<3),F3; OUTPUT_PAIR
#define FOUR(skip,hi,lo) \
	JOIN(0,0,skip,hi,lo); JOIN(4,2,skip,hi,lo); \
	JOIN(8,4,skip,hi,lo); JOIN(9,30,skip,hi,lo); ADD $17,R1

#define COMPACT(off,pos) \
	MOVD off(R1),R8; \
	UBFX $(pos+4),R8,$10,R10; UBFX $(pos+21),R8,$10,R12; \
	MOVBU (R7)(R10),R10; MOVBU (R7)(R12),R12; \
	UBFX $pos,R8,$9,R9; UBFX $(pos+17),R8,$9,R11; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R2)(R11<<3),F2; \
	UBFX $(pos+14),R8,$3,R9; UBFX $(pos+31),R8,$3,R11; \
	ADD R10<<2,R9,R10; ADD R12<<2,R11,R12; \
	FMOVD (R2)(R10<<3),F1; FMOVD (R2)(R12<<3),F3; OUTPUT_PAIR

TEXT ·joinedLanes(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD work+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD layout+32(FP),R5
	CMP $6,R5
	BEQ onetable
	CMP $3,R5
	BEQ selector
	CMP $4,R5
	BEQ small
	ADD $4096,R2,R4
	CMP $1,R5
	BEQ eight
	CMP $5,R5
	BEQ expanded
	ADD $8192,R2,R4
sixteen:
	FOUR(7,10,11)
	SUBS $8,R3
	BNE sixteen
	RET
eight:
	FOUR(8,9,11)
	SUBS $8,R3
	BNE eight
	RET
expanded:
	FOUR(8,9,13)
	SUBS $8,R3
	BNE expanded
	RET
small:
	MOVD R2,R4
	ADD $2520,R2
eighteen:
	JOIN(0,0,9,9,9); JOIN(4,4,9,9,9); JOIN(9,0,9,9,9); JOIN(10,28,9,9,9)
	ADD $18,R1
	SUBS $8,R3
	BNE eighteen
	RET
onetable:
	MOVD R2,R4
overlay:
	FOUR(6,11,9)
	SUBS $8,R3
	BNE overlay
	RET
selector:
	MOVD starts+40(FP),R7
compact:
	COMPACT(0,0); COMPACT(4,2); COMPACT(8,4); COMPACT(9,30)
	ADD $17,R1
	SUBS $8,R3
	BNE compact
	RET
