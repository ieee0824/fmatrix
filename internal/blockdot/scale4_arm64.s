//go:build chainbench && !purego

#include "textflag.h"

DATA ·scaleOrder<>+0(SB)/8, $0x3121110130201000
DATA ·scaleOrder<>+8(SB)/8, $0x3323130332221202
GLOBL ·scaleOrder<>(SB), RODATA|NOPTR, $16

// One signed coefficient per row, including -128.
TEXT ·scalePositions4(SB),NOSPLIT,$0-40
	MOVD b+0(FP), R7
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD sizes+24(FP), R3
	MOVD m+32(FP), R4
	MOVD $·scaleOrder<>(SB), R6
	VLD1 (R6), [V31.B16]
row:
	MOVWU.P 4(R3), R11
	VDUP R11, V16.B16
	LSR $8, R11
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

DATA ·quadMasks<>+0(SB)/4, $0x00000000
DATA ·quadMasks<>+4(SB)/4, $0x00000001
DATA ·quadMasks<>+8(SB)/4, $0x00000100
DATA ·quadMasks<>+12(SB)/4, $0x00000101
DATA ·quadMasks<>+16(SB)/4, $0x00010000
DATA ·quadMasks<>+20(SB)/4, $0x00010001
DATA ·quadMasks<>+24(SB)/4, $0x00010100
DATA ·quadMasks<>+28(SB)/4, $0x00010101
DATA ·quadMasks<>+32(SB)/4, $0x01000000
DATA ·quadMasks<>+36(SB)/4, $0x01000001
DATA ·quadMasks<>+40(SB)/4, $0x01000100
DATA ·quadMasks<>+44(SB)/4, $0x01000101
DATA ·quadMasks<>+48(SB)/4, $0x01010000
DATA ·quadMasks<>+52(SB)/4, $0x01010001
DATA ·quadMasks<>+56(SB)/4, $0x01010100
DATA ·quadMasks<>+60(SB)/4, $0x01010101
GLOBL ·quadMasks<>(SB), RODATA|NOPTR, $64

// R12: low four bits indicate active positions; high twelve bits
// already give the 16-byte offset of the four adjacent RHS rows.
DATA ·quadTranspose<>+0(SB)/8, $0x0d0905010c080400
DATA ·quadTranspose<>+8(SB)/8, $0x0f0b07030e0a0602
GLOBL ·quadTranspose<>(SB), RODATA|NOPTR, $16

#define QUAD_ADDR \
	MOVHU.P 2(R2), R12; AND $15, R12, R13; BIC $15, R12, R14; \
	ADD R14, R7, R14; VLD1 (R14), [V24.B16]

#define QUAD_SUM \
	VTBL V30.B16, [V24.B16], V20.B16; \
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]

#define QUAD_LUT \
	QUAD_ADDR; FMOVS (R6)(R13<<2), F16; QUAD_SUM

#define QUAD_GPR \
	QUAD_ADDR; MUL R8, R13, R13; ANDW $0x01010101, R13, R13; \
	FMOVD R13, F16; QUAD_SUM

TEXT ·scaleMasks4(SB),NOSPLIT,$0-48
	MOVD b+0(FP), R7
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD sizes+24(FP), R3
	MOVD m+32(FP), R4
	MOVD rule+40(FP), R5
	MOVD $·quadMasks<>(SB), R6
	MOVD $0x204081, R8
	MOVD $·quadTranspose<>(SB), R9
	VLD1 (R9), [V30.B16]
row:
	MOVWU.P 4(R3), R11
	MOVB R11, R10
	VDUP R10, V5.S4
	LSR $8, R11
	VEOR V0.B16, V0.B16, V0.B16
	CMP $1, R5
	BNE multiply
	SUBS $4, R11
	BLT tail
table:
	QUAD_LUT
	QUAD_LUT
	QUAD_LUT
	QUAD_LUT
	SUBS $4, R11
	BGE table
tail:
	ADDS $4, R11
	BEQ output
left:
	QUAD_LUT
	SUBS $1, R11
	BNE left
	B output
multiply:
	SUBS $4, R11
	BLT rest
loop:
	QUAD_GPR
	QUAD_GPR
	QUAD_GPR
	QUAD_GPR
	SUBS $4, R11
	BGE loop
rest:
	ADDS $4, R11
	BEQ output
one:
	QUAD_GPR
	SUBS $1, R11
	BNE one
output:
	WORD $0x4ea59c00 // MUL V0.4S, V0.4S, V5.4S
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R4
	BNE row
	RET
