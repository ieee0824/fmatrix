//go:build !purego

#include "textflag.h"

// Load four 16-bit indices and the four signed low bytes of the same
// words. Gather one 32-bit B row per index. The four-register lookup
// transposes those rows in registers. No table, no overread at k-1.
DATA ·csrOrder<>+0(SB)/8, $0xffffffff0c080400
DATA ·csrOrder<>+8(SB)/8, $0xffffffffffffffff
DATA ·csrOrder<>+16(SB)/8, $0x3121110130201000
DATA ·csrOrder<>+24(SB)/8, $0x3323130332221202
GLOBL ·csrOrder<>(SB), RODATA|NOPTR, $32

TEXT ·dotCSRRows4(SB),NOSPLIT,$0-40
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD items+16(FP), R2
	MOVD ends+24(FP), R3
	MOVD m+32(FP), R4
	MOVD $·csrOrder<>(SB), R5
	VLD1 (R5), [V30.B16, V31.B16]
	MOVD $0, R5
row:
	MOVWU.P 4(R3), R6
	VEOR V0.B16, V0.B16, V0.B16
	SUB R5, R6, R7
	MOVD R6, R5
	SUBS $4, R7, R7
	BLT rest
group:
	MOVHU 2(R2), R8
	MOVHU 6(R2), R9
	MOVHU 10(R2), R10
	MOVHU 14(R2), R11
	VLD1.P 16(R2), [V17.B16]
	FMOVS (R0)(R8<<2), F24
	FMOVS (R0)(R9<<2), F25
	FMOVS (R0)(R10<<2), F26
	FMOVS (R0)(R11<<2), F27
	VTBL V30.B16, [V17.B16], V16.B16
	VTBL V31.B16, [V24.B16, V25.B16, V26.B16, V27.B16], V20.B16
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]
	SUBS $4, R7, R7
	BGE group
rest:
	ADDS $4, R7, R7
	BEQ emit
one:
	MOVHU 2(R2), R8
	FMOVS.P 4(R2), F17
	FMOVS (R0)(R8<<2), F24
	VTBL V30.B16, [V17.B16], V16.B16
	VTBL V31.B16, [V24.B16], V20.B16
	WORD $0x4f90e280 // SDOT V0.4S, V20.16B, V16.4B[0]
	SUBS $1, R7, R7
	BNE one
emit:
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R4, R4
	BNE row
	RET
