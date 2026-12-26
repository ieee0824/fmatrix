//go:build !purego && !armprobe

#include "textflag.h"

// Compare the full words for the top bit of the two-bit permutation.
// Their top fields are distinct, as are their low fields. ADC collects
// the carries. Shift a 64-bit mask so z=4 clears all four low bytes.
TEXT ·orderRows(SB),NOSPLIT,$0-56
	MOVD dst+0(FP), R0
	MOVD b+8(FP), R1
	MOVD codes+16(FP), R2
	MOVD table+24(FP), R3
	MOVD rows+32(FP), R17
	MOVD lo+40(FP), R19
	MOVD hi+48(FP), R20
	MOVD $0x40404040, R21
row:
	LDPW.P 8(R2), (R4,R5)
	MOVBU.P 1(R20), R6
	MOVHU.P 2(R19), R16
	ORRW R6<<16,R16
	UBFX $20,R4,$1,R22
	CMPW R5,R4
	ADCW R22,R22,R22
	AND $1023,R4,R7
	UBFX $10,R4,$10,R8
	LSRW $21,R4,R9
	FMOVD (R3)(R7<<3), F0
	FMOVD (R3)(R8<<3), F1
	FMOVD (R3)(R9<<3), F2
	AND $1023,R5,R10
	UBFX $10,R5,$11,R11
	LSRW $21,R5,R12
	FMOVD (R3)(R10<<3), F3
	FMOVD (R3)(R11<<3), F4
	FMOVD (R3)(R12<<3), F5
	CMP R10,R7
	ADCW R22,R22,R22
	LSL $3,R22
	LSL R22,R21,R6
	ANDW $0xfff,R16,R23
	ANDW $0xfff000,R16
	ORRW R16<<4,R23
	ANDW $0x003f003f,R23,R16
	ANDW $0x0fc00fc0,R23
	ORRW R23<<2,R16
	ORRW R16,R6
	AND $255,R6,R13
	UBFX $8,R6,$8,R14
	UBFX $16,R6,$8,R15
	LSRW $24,R6,R16
	FMOVS (R1)(R13<<2), F6
	FMOVS (R1)(R14<<2), F7
	FMOVS (R1)(R15<<2), F8
	FMOVS (R1)(R16<<2), F9
	WORD $0x0e261000 // SADDW V0.8H,V0.8H,V6.8B
	WORD $0x0e271021
	WORD $0x0e281042
	WORD $0x0e291063
	VADD V1.H4, V0.H4, V0.H4
	VADD V3.H4, V2.H4, V2.H4
	VADD V5.H4, V4.H4, V4.H4
	VADD V2.H4, V0.H4, V0.H4
	VADD V4.H4, V0.H4, V0.H4
	VSXTL V0.H4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS $1, R17
	BNE row
	RET
