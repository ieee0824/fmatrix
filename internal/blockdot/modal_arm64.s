//go:build chainbench && !purego

#include "textflag.h"

// The exceptional part uses the same 4-by-4 transpose as three-byte CSR.
DATA ·modalTranspose<>+0(SB)/8, $0x3121110130201000
DATA ·modalTranspose<>+8(SB)/8, $0x3323130332221202
GLOBL ·modalTranspose<>(SB), RODATA|NOPTR, $16

#define LOAD4 \
	MOVHU 2(R2), R13; MOVHU 4(R2), R14; MOVHU 6(R2), R15; MOVHU.P 8(R2), R12; \
	FMOVS (R7)(R12<<2), F24; FMOVS (R7)(R13<<2), F25; \
	FMOVS (R7)(R14<<2), F26; FMOVS (R7)(R15<<2), F27

// R10 common positions, R11 explicit values. Each right row is a
// signed vector of four bytes. FMOVS clears the unused upper lanes.
TEXT ·modalRows4(SB),NOSPLIT,$0-56
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD val+24(FP), R3
	MOVD headers+32(FP), R4
	MOVD rows+40(FP), R5
	MOVD segments+48(FP), R6
	MOVD $·modalTranspose<>(SB), R7
	VLD1 (R7), [V31.B16]
row:
	MOVD R0, R7
	MOVD R6, R8
	VEOR V0.B16, V0.B16, V0.B16
segment:
	MOVWU.P 4(R4), R9
	AND $65535, R9, R11
	TBNZ $31, R9, arc
	LSR $24, R9, R10
	LSR $16, R9, R16
	MOVB R16, R16
	CBZ R16, direct
	CBNZ R10, common
	ADD $1, R11, R10
	MOVD $0, R11
common:
	VDUP R16, V5.S4
chunk:
	MOVD $256, R17
	CMP R17, R10
	CSEL LT, R10, R17, R17
	SUB R17, R10, R10
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	SUBS $4, R17, R17
	BLT commonTail
four:
	LOAD4
	WORD $0x0e381021 // SADDW V1.8H, V1.8H, V24.8B
	WORD $0x0e391042 // SADDW V2.8H, V2.8H, V25.8B
	WORD $0x0e3a1021 // SADDW V1.8H, V1.8H, V26.8B
	WORD $0x0e3b1042 // SADDW V2.8H, V2.8H, V27.8B
	SUBS $4, R17, R17
	BGE four
commonTail:
	VADD V2.H8, V1.H8, V1.H8
	ADDS $4, R17, R17
	BEQ scale
left:
	MOVHU.P 2(R2), R12
	FMOVS (R7)(R12<<2), F24
	WORD $0x0e381021 // SADDW V1.8H, V1.8H, V24.8B
	SUBS $1, R17, R17
	BNE left
scale:
	VSSHLL $0, V1.H4, V1.S4
	WORD $0x4ea59420 // MLA V0.4S, V1.4S, V5.4S
	CBNZ R10, chunk
	CBZ R11, advance
exceptions:
	SUBS $4, R11, R11
	BLT rest
blocks:
	LOAD4
	FMOVS.P 4(R3), F16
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
direct:
	// Nonzero short tag and low half: v=1..127, c=128.
	CBZ R10, ungrouped
	CBZ R11, ungrouped
	MOVD R10, R16
	MOVD $128, R10
	B common
ungrouped:
	ADD R10<<16, R11, R11
	CBNZ R11, exceptions
	B advance
arc:
	LSR $16, R9, R10
	AND $32767, R10, R10
	// A short non-wrapping arc encodes a negative value at c=128.
	CMP $128, R10
	BGE regular
	CMP $65408, R11
	BGE regular
	SUB $128, R10, R16
	MOVD $128, R10
	ADD $1, R11
	B common
regular:
	ADD R11, R10, R10
	ADD $1, R10, R10
	AND $65535, R10, R10
	SUBS R11, R10, R17
	CSEL LT, R10, R11, R11
	CNEG LT, R17, R10
	ADD $1, R11, R11
	MOVB.P 1(R3), R16
	B common
