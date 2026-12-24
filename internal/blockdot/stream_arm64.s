//go:build !purego

#include "textflag.h"

DATA ·pairOrder<>+0(SB)/8, $0x0705060403010200
DATA ·pairOrder<>+8(SB)/8, $0x0f0d0e0c0b090a08
GLOBL ·pairOrder<>(SB), RODATA|NOPTR, $16

// A sparse word has a 12-bit slot u at bit 20, a hole of four bits
// and two signed bytes. A variable 32-bit shift uses the bottom five
// bits of 16*u, i.e. 0 or 16. Only one half of the SDOT lane is active.
#define EXCEPTION \
	MOVWU.P 4(R3), R13; \
	LSR $21, R13, R14; \
	ADD R14<<4, R8, R14; \
	VLD1 (R14), [V24.B16]; \
	LSR $16, R13, R15; \
	AND $65535, R13, R16; \
	LSLW R15, R16, R16; \
	FMOVD R16, F16

// As in the ARMv6 stream, the last dense range has a multiple of
// eight slots, every earlier range one less. Each segment spans at
// most 4096 slots, now 32 KiB of B. All streams advance monotonically.
TEXT ·dotStream4(SB),NOSPLIT,$0-64
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD desc+16(FP), R2
	MOVD items+24(FP), R3
	MOVD row+32(FP), R4
	MOVD extras+40(FP), R5
	MOVD m+48(FP), R6
	MOVD segments+56(FP), R7
	MOVD $·pairOrder<>(SB), R8
	VLD1 (R8), [V31.B16]
row:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	MOVD R0, R8
	MOVD R7, R9
segment:
	MOVWU.P 4(R2), R10
	CBZ R10, emit
	MOVD R10, R11
	TBZ $31, R10, sparse
	TBZ $30, R10, dense
	MOVWU.P 4(R5), R11
sparse:
	SUBS $4, R11, R11
	BLT rest
loop4:
	EXCEPTION
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e301 // SDOT V1.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e302 // SDOT V2.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e303 // SDOT V3.4S, V24.16B, V16.4B[0]
	SUBS $4, R11, R11
	BGE loop4
rest:
	ADDS $4, R11, R11
	BEQ seen
loop1:
	EXCEPTION
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	SUBS $1, R11, R11
	BNE loop1
seen:
	TBZ $31, R10, emit
dense:
	UBFX $16, R10, $12, R12
	ADD R12<<3, R8, R12
run:
	AND $65535, R10, R11
block:
	VLD1.P 16(R4), [V17.B16]
	VLD1.P 64(R12), [V24.B16, V25.B16, V26.B16, V27.B16]
	VTBL V31.B16, [V17.B16], V16.B16
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
	SUBS $8, R11, R11
	BGT block
	BLT more
emit:
	ADD $32768, R8, R8
	SUBS $1, R9, R9
	BNE segment
	VADD V1.S4, V0.S4, V0.S4
	VADD V3.S4, V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R6, R6
	BNE row
	RET
more:
	MOVWU.P 4(R5), R10
	ADD R10>>17, R12, R12
	B run
