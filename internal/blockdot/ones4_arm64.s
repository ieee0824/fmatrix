//go:build chainbench && !purego

#include "textflag.h"

DATA ·unitOrder<>+0(SB)/8, $0x3121110130201000
DATA ·unitOrder<>+8(SB)/8, $0x3323130332221202
GLOBL ·unitOrder<>(SB), RODATA|NOPTR, $16

// Three-byte CSR with a fixed coefficient vector of ones.
TEXT ·unitRows4(SB),NOSPLIT,$0-40
	MOVD b+0(FP), R7
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD sizes+24(FP), R3
	MOVD m+32(FP), R4
	MOVD $·unitOrder<>(SB), R6
	VLD1 (R6), [V31.B16]
	MOVD $1, R6
	VDUP R6, V16.B16
row:
	MOVWU.P 4(R3), R11
	VEOR V0.B16, V0.B16, V0.B16
	SUBS $4, R11, R11
	BLT rest
blocks:
	MOVHU 2(R2), R13
	MOVHU 4(R2), R14
	MOVHU 6(R2), R15
	MOVHU.P 8(R2), R12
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
	FMOVS (R7)(R12<<2), F24
	VTBL V31.B16, [V24.B16], V20.B16
	WORD $0x4f90e280
	SUBS $1, R11, R11
	BNE one
advance:
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R4, R4
	BNE row
	RET
