//go:build !armprobe && !purego

#include "textflag.h"
#include "digits_arm64.h"

// Each block of 8 rows has exactly w bytes. Each of the four
// unaligned loads covers one pair of rows. The last load ends
// at the very last byte, even when the block ends at a page edge.
#define LANES(off,pos,l,r) \
	MOVD off(R1),R8; UBFX $pos,R8,$l,R9; UBFX $(pos+l),R8,$r,R10; \
	UBFX $(pos+l+r),R8,$l,R11; UBFX $(pos+l+r+l),R8,$r,R12; \
	FMOVD (R2)(R9<<3),F0; FMOVD (R2)(R10<<3),F1; \
	FMOVD (R2)(R11<<3),F2; FMOVD (R2)(R12<<3),F3; \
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
#define LOOPS(pair,step) \
	CMP $19,R5; BEQ bits19; CMP $20,R5; BEQ bits20; \
bits24: \
	pair(0,0,12,12); pair(6,0,12,12); pair(12,0,12,12); pair(16,16,12,12); \
	ADD $24,R1; SUBS $step,R3; BNE bits24; RET; \
bits20: \
	pair(0,0,10,10); pair(5,0,10,10); pair(10,0,10,10); pair(12,24,10,10); \
	ADD $20,R1; SUBS $step,R3; BNE bits20; RET; \
bits19: \
	pair(0,0,9,10); pair(4,6,9,10); pair(9,4,9,10); pair(11,26,9,10); \
	ADD $19,R1; SUBS $step,R3; BNE bits19; RET

TEXT ·tightLanes(SB),NOSPLIT,$0-40
	INIT
	LOOPS(LANES,8)

TEXT ·tightDigits(SB),NOSPLIT,$0-48
	INIT
	SUB $2,R2,R4
	MOVD correction+40(FP),R15
	MOVD $0x800800800800,R16
	// The eight OUTPUT48 operations have already decremented R3.
	LOOPS(DIGITS,0)
