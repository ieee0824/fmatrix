//go:build !armprobe && !purego

#include "textflag.h"
#include "digits_arm64.h"

// Each block of 8 rows has exactly w bytes. Each of the four
// unaligned loads covers one pair of rows. The last load ends
// at the very last byte, even when the block ends at a page edge.
#define LANES(off,pos,l,r) \
	MOVD off(R1),R8; UBFX $pos,R8,$l,R9; UBFX $(pos+l),R8,$r,R10; \
	UBFX $(pos+l+r),R8,$l,R11; UBFX $(pos+l+r+l),R8,$r,R12; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R4)(R10<<3),F1; \
	FMOVD (R2)(R11<<3),F2; FMOVD (R4)(R12<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define DIGIT(pos,l,r) \
	GET48(pos,l,R2,R9); GET48((pos+l),r,R4,R10); \
	ADD R10>>16,R9,R9; ADD R15,R9,R9; OUTPUT48
#define DIGITS(off,pos,l,r) \
	MOVD off(R1),R8; DIGIT(pos,l,r); DIGIT((pos+l+r),l,r)

#define INIT \
	MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD work+16(FP),R2; \
	MOVD rows+24(FP),R3; MOVD width+32(FP),R5
#define LOOPS(pair,step,bias) \
	CMP $18,R5; BEQ fixed18; CMP $19,R5; BEQ bits19; CMP $20,R5; BEQ bits20; \
bits24: \
	pair(0,0,12,12); pair(6,0,12,12); pair(12,0,12,12); pair(16,16,12,12); \
	ADD $24,R1; SUBS $step,R3; BNE bits24; RET; \
bits20: \
	pair(0,0,10,10); pair(5,0,10,10); pair(10,0,10,10); pair(12,24,10,10); \
	ADD $20,R1; SUBS $step,R3; BNE bits20; RET; \
bits19: \
	pair(0,0,9,10); pair(4,6,9,10); pair(9,4,9,10); pair(11,26,9,10); \
	ADD $19,R1; SUBS $step,R3; BNE bits19; RET; \
fixed18: \
	ADD $bias,R4; \
bits18: \
	pair(0,0,9,9); pair(4,4,9,9); pair(9,0,9,9); pair(10,28,9,9); \
	ADD $18,R1; SUBS $step,R3; BNE bits18; RET

TEXT ·tightLanes(SB),NOSPLIT,$0-40
	INIT
	MOVD R2,R4
	LOOPS(LANES,8,2712)

TEXT ·tightDigits(SB),NOSPLIT,$0-48
	INIT
	SUB $2,R2,R4
	MOVD correction+40(FP),R15
	MOVD $0x800800800800,R16
	// The eight OUTPUT48 operations have already decremented R3.
	LOOPS(DIGITS,0,2034)

// Descriptor d defines two bases, 2*(d&63) and d>>6. The common
// rotation adds 76*r to each. The first ID cannot turn the corner.
#define REGISTER(pos) \
	UBFX $(pos+4),R8,$9,R9; UBFX $(pos+13),R8,$4,R11; \
	MOVHU (R7)(R9<<1),R9; MUL R6,R11,R11; \
	UBFX $pos,R8,$1,R12; UBFX $(pos+1),R8,$3,R13; \
	AND $63,R9,R10; ADD R10<<1,R12,R12; ADD R11,R12,R12; \
	ADD R9>>6,R13,R13; ADD R11,R13,R13; \
	SUBS $836,R13,R10; CSEL HS,R10,R13,R13
#define ORBIT_PAIR(off,pos) \
	MOVD off(R1),R8; REGISTER(pos); \
	FMOVD (R2)(R12<<3),F0; FMOVD (R2)(R13<<3),F1; REGISTER((pos+17)); \
	FMOVD (R2)(R12<<3),F2; FMOVD (R2)(R13<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define ORBIT_ONE(pos) \
	REGISTER(pos); ADD R12<<1,R12,R9; ADD R13<<1,R13,R10; \
	ADD R9<<1,R2,R9; ADD R10<<1,R2,R10; MOVD (R9),R9; MOVD (R10),R10; \
	ADD R10,R9,R9; ADD R15,R9,R9; OUTPUT48
#define ORBIT_TWO(off,pos) \
	MOVD off(R1),R8; ORBIT_ONE(pos); ORBIT_ONE((pos+17))
#define ORBIT_INIT \
	MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD work+16(FP),R2; \
	MOVD rows+24(FP),R3; MOVD $76,R6
#define ORBIT_BODY(pair) \
	pair(0,0); pair(4,2); pair(8,4); pair(9,30); ADD $17,R1

TEXT ·orbitLanes(SB),NOSPLIT,$0-40
	ORBIT_INIT
	MOVD descriptors+32(FP),R7
lanes:
	ORBIT_BODY(ORBIT_PAIR)
	SUBS $8,R3
	BNE lanes
	RET

TEXT ·orbitDigits(SB),NOSPLIT,$0-48
	ORBIT_INIT
	MOVD descriptors+32(FP),R7
	MOVD correction+40(FP),R15
	MOVD $0x800800800800,R16
digits:
	ORBIT_BODY(ORBIT_TWO)
	BNE digits
	RET
