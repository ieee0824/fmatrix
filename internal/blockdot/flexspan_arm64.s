//go:build chainbench && !purego

#include "textflag.h"

// V30 transposes four consecutive raw rows in one 16-byte vector.
// V31 transposes four unrelated rows loaded into separate registers.
DATA ·spanOrder<>+0(SB)/8, $0x0d0905010c080400
DATA ·spanOrder<>+8(SB)/8, $0x0f0b07030e0a0602
DATA ·spanOrder<>+16(SB)/8, $0x3121110130201000
DATA ·spanOrder<>+24(SB)/8, $0x3323130332221202
GLOBL ·spanOrder<>(SB), RODATA|NOPTR, $32

#define SPAN4 \
	FMOVS.P 4(R20), F16; VLD1.P 16(R17), [V24.B16]; \
	VTBL V30.B16, [V24.B16], V20.B16; \
	WORD $0x4f90e280

TEXT ·flexRows4(SB),NOSPLIT,$0-72
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD val+24(FP), R3
	MOVD desc+32(FP), R4
	MOVD rows+40(FP), R5
	MOVD segments+48(FP), R6
	MOVD spans+56(FP), R19
	MOVD quads+64(FP), R20
	MOVD $·spanOrder<>(SB), R7
	VLD1 (R7), [V30.B16,V31.B16]
row:
	MOVD R0, R7
	MOVD R6, R8
	VEOR V0.B16, V0.B16, V0.B16
segment:
	MOVWU.P 4(R4), R9
	AND $131071, R9, R11
	LSR $17, R9, R10
	CBZ R10, singles
span:
	MOVWU.P 4(R19), R9
	AND $65535, R9, R17
	ADD R17<<2, R7, R17
	LSR $16, R9, R16
	CMP $4, R16
	BLT short
	SUB $4, R16
long:
	SPAN4
	SPAN4
	SPAN4
	SPAN4
	SUBS $4, R16
	BGE long
	ADDS $4, R16
	BEQ next
short:
	SPAN4
	SUBS $1, R16
	BNE short
next:
	SUBS $1, R10
	BNE span
singles:
	CBZ R11, advance
	SUBS $4, R11, R11
	BLT rest
blocks:
	MOVHU 2(R2), R13
	MOVHU 4(R2), R14
	MOVHU 6(R2), R15
	MOVHU.P 8(R2), R12
	FMOVS.P 4(R3), F16
	FMOVS (R7)(R12<<2), F24
	FMOVS (R7)(R13<<2), F25
	FMOVS (R7)(R14<<2), F26
	FMOVS (R7)(R15<<2), F27
	VTBL V31.B16, [V24.B16,V25.B16,V26.B16,V27.B16], V20.B16
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]
	SUBS $4, R11, R11
	BGE blocks
rest:
	ADDS $4, R11, R11
	BEQ advance
one:
	MOVHU.P 2(R2), R12
	MOVBU.P 1(R3), R13
	FMOVS (R7)(R12<<2), F24
	FMOVD R13, F16
	VTBL V31.B16, [V24.B16], V20.B16
	WORD $0x4f90e280
	SUBS $1, R11, R11
	BNE one
advance:
	ADD $262144, R7, R7
	SUBS $1, R8, R8
	BNE segment
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R5, R5
	BNE row
	RET
