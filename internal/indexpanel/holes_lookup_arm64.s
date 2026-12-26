//go:build !armprobe && !purego

#include "textflag.h"
#include "digits_arm64.h"

#define LOOKUP_INIT \
	MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD work+16(FP),R2; \
	MOVD rows+24(FP),R3; MOVD partners+32(FP),R7
#define LOOKUP_BODY(pair) \
	pair(0,0); pair(4,2); pair(8,4); pair(9,30); ADD $17,R1

// The two extracts overlap by five bits. Both first operands can be
// read while the two smaller dependent loads are still in flight.
#define LOOKUP_PAIR(off,pos) \
	MOVD off(R1),R8; \
	UBFX $pos,R8,$13,R10; UBFX $(pos+17),R8,$13,R12; \
	MOVHU (R7)(R10<<1),R10; MOVHU (R7)(R12<<1),R12; \
	UBFX $(pos+8),R8,$9,R9; UBFX $(pos+25),R8,$9,R11; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R2)(R11<<3),F2; \
	FMOVD (R2)(R10<<3),F1; FMOVD (R2)(R12<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define LOOKUP_ONE(pos) \
	UBFX $pos,R8,$13,R10; MOVHU (R7)(R10<<1),R10; \
	GET48((pos+8),9,R2,R9); ADD R10<<1,R10,R10; ADD R10<<1,R2,R10; \
	MOVD (R10),R10; ADD R10,R9,R9; ADD R15,R9,R9; OUTPUT48
#define LOOKUP_TWO(off,pos) \
	MOVD off(R1),R8; LOOKUP_ONE(pos); LOOKUP_ONE((pos+17))

TEXT ·lookupLanes(SB),NOSPLIT,$0-40
	LOOKUP_INIT
lanes:
	LOOKUP_BODY(LOOKUP_PAIR)
	SUBS $8,R3
	BNE lanes
	RET

TEXT ·lookupDigits(SB),NOSPLIT,$0-48
	LOOKUP_INIT
	MOVD correction+40(FP),R15
	MOVD $0x800800800800,R16
digits:
	LOOKUP_BODY(LOOKUP_TWO)
	BNE digits
	RET

// The second selector now addresses a byte. Its value names four
// consecutive recipes. The top two bits of each row choose one of them.
#define BLOCK_PAIR(off,pos) \
	MOVD off(R1),R8; \
	UBFX $(pos+4),R8,$11,R10; UBFX $(pos+21),R8,$11,R12; \
	MOVBU (R7)(R10),R10; MOVBU (R7)(R12),R12; \
	UBFX $pos,R8,$9,R9; UBFX $(pos+17),R8,$9,R11; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R2)(R11<<3),F2; \
	UBFX $(pos+15),R8,$2,R9; UBFX $(pos+32),R8,$2,R11; \
	ADD R10<<2,R9,R10; ADD R12<<2,R11,R12; \
	FMOVD (R2)(R10<<3),F1; FMOVD (R2)(R12<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define BLOCK_ONE(pos) \
	UBFX $(pos+4),R8,$11,R10; MOVBU (R7)(R10),R10; \
	GET48(pos,9,R2,R9); UBFX $(pos+15),R8,$2,R11; ADD R10<<2,R11,R10; \
	ADD R10<<1,R10,R10; ADD R10<<1,R2,R10; \
	MOVD (R10),R10; ADD R10,R9,R9; ADD R15,R9,R9; OUTPUT48
#define BLOCK_TWO(off,pos) \
	MOVD off(R1),R8; BLOCK_ONE(pos); BLOCK_ONE((pos+17))

TEXT ·blockLanes(SB),NOSPLIT,$0-40
	LOOKUP_INIT
lanes:
	LOOKUP_BODY(BLOCK_PAIR)
	SUBS $8,R3
	BNE lanes
	RET

TEXT ·blockDigits(SB),NOSPLIT,$0-48
	LOOKUP_INIT
	MOVD correction+40(FP),R15
	MOVD $0x800800800800,R16
digits:
	LOOKUP_BODY(BLOCK_TWO)
	BNE digits
	RET
