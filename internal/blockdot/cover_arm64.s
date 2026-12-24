//go:build !purego

#include "textflag.h"

// All covered weights are already in natural byte order. The kernel
// can omit both the per-block VTBL and the exception path. An empty
// segment still consumes exactly one descriptor.
TEXT ·dotCoverRows4(SB),NOSPLIT,$0-56
	PCALIGN $64
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD desc+16(FP), R2
	MOVD row+24(FP), R3
	MOVD extras+32(FP), R4
	MOVD m+40(FP), R5
	MOVD segments+48(FP), R6
row:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	MOVD R6, R7
	MOVD R0, R8
segment:
	MOVWU.P 4(R2), R9
	CBZ R9, emit
	UBFX $16, R9, $12, R11
	ADD R11<<3, R8, R11
run:
	AND $65535, R9, R10
block:
	VLD1.P 64(R11), [V24.B16, V25.B16, V26.B16, V27.B16]
	VLD1.P 16(R3), [V16.B16]
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
	SUBS $8, R10, R10
	BGT block
	BLT more
emit:
	ADD $32768, R8, R8
	SUBS $1, R7, R7
	BNE segment
	VADD V1.S4, V0.S4, V0.S4
	VADD V3.S4, V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R5, R5
	BNE row
	RET
more:
	MOVWU.P 4(R4), R9
	ADD R9>>17, R11, R11
	B run
