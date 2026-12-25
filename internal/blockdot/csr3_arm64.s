//go:build chainbench && !purego

#include "textflag.h"

// Transpose four independent 4-byte right rows. The scalar FMOVS
// and FMOVD clear their high bytes, including in the 1..3 tail.
DATA ·csr3Order<>+0(SB)/8, $0x3121110130201000
DATA ·csr3Order<>+8(SB)/8, $0x3323130332221202
GLOBL ·csr3Order<>(SB), RODATA|NOPTR, $16

TEXT ·dotCSR3Rows4(SB),NOSPLIT,$0-56
	PCALIGN $64
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD val+24(FP), R3
	MOVD ends+32(FP), R4
	MOVD m+40(FP), R5
	MOVD segments+48(FP), R6
	MOVD $·csr3Order<>(SB), R7
	VLD1 (R7), [V31.B16]
	MOVD $0, R7
row:
	MOVD R0, R8
	MOVD R6, R9
	VEOR V0.B16, V0.B16, V0.B16
segment:
	MOVWU.P 4(R4), R10
	SUB R7, R10, R11
	MOVD R10, R7
	SUBS $4, R11, R11
	BLT rest
group:
	MOVHU 2(R2), R13
	MOVHU 4(R2), R14
	MOVHU 6(R2), R15
	MOVHU.P 8(R2), R12
	FMOVS.P 4(R3), F16
	FMOVS (R8)(R12<<2), F24
	FMOVS (R8)(R13<<2), F25
	FMOVS (R8)(R14<<2), F26
	FMOVS (R8)(R15<<2), F27
	VTBL V31.B16, [V24.B16,V25.B16,V26.B16,V27.B16], V20.B16
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]
	SUBS $4, R11, R11
	BGE group
rest:
	ADDS $4, R11, R11
	BEQ advance
one:
	MOVHU.P 2(R2), R12
	MOVBU.P 1(R3), R13
	FMOVS (R8)(R12<<2), F24
	FMOVD R13, F16
	VTBL V31.B16, [V24.B16], V20.B16
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]
	SUBS $1, R11, R11
	BNE one
advance:
	ADD $262144, R8, R8
	SUBS $1, R9, R9
	BNE segment
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R5, R5
	BNE row
	RET
