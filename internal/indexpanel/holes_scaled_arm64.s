//go:build !armprobe && !purego

#include "textflag.h"
#include "digits_arm64.h"

// Go assembler order for MADDW below is scale * rotation + descriptor.
// Arithmetic wraps at 32 bits, which implements both cyclic indices.
#define SIX(pos) \
	UBFX $pos,R8,$10,R9; UBFX $(pos+10),R8,$7,R11; \
	MOVWU (R7)(R9<<2),R9; MADDW R6,R9,R11,R9; \
	LSRW $22,R9,R12; AND $1023,R9,R13
#define SEVEN(pos) \
	UBFX $pos,R8,$9,R9; UBFX $(pos+9),R8,$5,R11; \
	MOVWU (R7)(R9<<2),R9; MADDW R6,R9,R11,R9; \
	UBFX $(pos+14),R8,$3,R13; UBFX $6,R9,$10,R12; ADD R9>>22,R13,R13
#define SCALE_PAIR(dec,off,pos) \
	MOVD off(R1),R8; dec(pos); \
	FMOVD (R2)(R12<<3),F0; FMOVD (R2)(R13<<3),F1; dec((pos+17)); \
	FMOVD (R2)(R12<<3),F2; FMOVD (R2)(R13<<3),F3; \
	VSHADD V1.H4,V0.H4,V0.H4; VSHADD V3.H4,V2.H4,V2.H4; \
	VSXTL V0.H4,V0.S4; VSXTL V2.H4,V2.S4; FSTPQ.P (F0,F2),32(R0)
#define SCALE_ONE(dec,pos) \
	dec(pos); ADD R12<<1,R12,R9; ADD R13<<1,R13,R10; \
	ADD R9<<1,R2,R9; ADD R10<<1,R2,R10; MOVD (R9),R9; MOVD (R10),R10; \
	ADD R10,R9,R9; ADD R15,R9,R9; OUTPUT48
#define SCALE_TWO(dec,off,pos) \
	MOVD off(R1),R8; SCALE_ONE(dec,pos); SCALE_ONE(dec,(pos+17))
#define SCALE_INIT \
	MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD work+16(FP),R2; \
	MOVD rows+24(FP),R3; MOVD desc+32(FP),R7; MOVWU scale+40(FP),R6
#define SCALE_BODY(pair,dec) \
	pair(dec,0,0); pair(dec,4,2); pair(dec,8,4); pair(dec,9,30); ADD $17,R1

TEXT ·scaledLanes(SB),NOSPLIT,$0-44
	SCALE_INIT
	TBZ $0,R6,seven
six:
	SCALE_BODY(SCALE_PAIR,SIX)
	SUBS $8,R3
	BNE six
	RET
seven:
	SCALE_BODY(SCALE_PAIR,SEVEN)
	SUBS $8,R3
	BNE seven
	RET

TEXT ·scaledDigits(SB),NOSPLIT,$0-56
	SCALE_INIT
	MOVD correction+48(FP),R15
	MOVD $0x800800800800,R16
	TBZ $0,R6,seven
six:
	SCALE_BODY(SCALE_TWO,SIX)
	BNE six
	RET
seven:
	SCALE_BODY(SCALE_TWO,SEVEN)
	BNE seven
	RET
