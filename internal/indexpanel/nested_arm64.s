//go:build !purego && !armprobe

#include "textflag.h"

// Load exactly twelve or eleven bytes. The choice and the pair count
// are fixed for the entire plan. No per-row branches on data or width.
#define FULL \
	LDPW 4(R2), (R5,R6); MOVWU.P 12(R2), R4
#define NARROW \
	LDPW.P 8(R2), (R4,R5); MOVHU.P 2(R19), R6; \
	MOVBU.P 1(R20), R16; ORRW R16<<16,R6
#define SEVEN \
	AND $1023,R4,R7; UBFX $10,R4,$10,R8; LSRW $20,R4,R9; \
	FMOVD (R3)(R7<<3), F0; FMOVD (R3)(R8<<3), F1; FMOVD (R3)(R9<<3), F2; \
	AND $1023,R5,R10; UBFX $10,R5,$11,R11; LSRW $21,R5,R12; \
	FMOVD (R3)(R10<<3), F3; FMOVD (R3)(R11<<3), F4; FMOVD (R3)(R12<<3), F5; \
	AND $1023,R6,R13; FMOVD (R3)(R13<<3), F6
// SADDW the signed singletons into the first two halfword sums.
#define SINGLES \
	UBFX $10,R6,$7,R14; LSRW $17,R6,R15; \
	FMOVS (R1)(R14<<2), F7; FMOVS (R1)(R15<<2), F8; \
	WORD $0x0e271000; WORD $0x0e281021
#define EIGHTH \
	LSRW $10,R6,R14; FMOVD (R3)(R14<<3), F7; VADD V7.H4,V6.H4,V6.H4
#define SUM \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; VADD V5.H4,V4.H4,V4.H4; \
	VADD V2.H4,V0.H4,V0.H4; VADD V6.H4,V4.H4,V4.H4; VADD V4.H4,V0.H4,V0.H4; \
	VSXTL V0.H4,V0.S4; VST1.P [V0.S4],16(R0); SUBS $1,R17

TEXT ·nestedRows(SB),NOSPLIT,$0-64
	MOVD dst+0(FP), R0
	MOVD b+8(FP), R1
	MOVD codes+16(FP), R2
	MOVD table+24(FP), R3
	MOVD rows+32(FP), R17
	MOVD pairs+40(FP), R4
	MOVD lo+48(FP), R19
	MOVD hi+56(FP), R20
	CMP $7,R4
	BNE eight
	CBNZ R19,narrow7
full7:
	FULL
	SEVEN
	SINGLES
	SUM
	BNE full7
	RET
narrow7:
	NARROW
	SEVEN
	SINGLES
	SUM
	BNE narrow7
	RET
eight:
	CBNZ R19,narrow8
full8:
	FULL
	SEVEN
	EIGHTH
	SUM
	BNE full8
	RET
narrow8:
	NARROW
	SEVEN
	EIGHTH
	SUM
	BNE narrow8
	RET
