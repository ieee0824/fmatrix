//go:build chainbench && !purego

#include "textflag.h"

// V30 transposes four consecutive raw rows in one 16-byte vector.
// V31 transposes four unrelated rows loaded into separate registers.
DATA ·jointOrder<>+0(SB)/8, $0x0d0905010c080400
DATA ·jointOrder<>+8(SB)/8, $0x0f0b07030e0a0602
DATA ·jointOrder<>+16(SB)/8, $0x3121110130201000
DATA ·jointOrder<>+24(SB)/8, $0x3323130332221202
GLOBL ·jointOrder<>(SB), RODATA|NOPTR, $32

#define SPAN4 \
	FMOVS.P 4(R20), F16; VLD1.P 16(R17), [V24.B16]; \
	VTBL V30.B16, [V24.B16], V20.B16; \
	WORD $0x4f90e280

#define LOAD4 \
	MOVHU 2(R2), R13; MOVHU 4(R2), R14; MOVHU 6(R2), R15; MOVHU.P 8(R2), R12; \
	FMOVS (R7)(R12<<2), F24; FMOVS (R7)(R13<<2), F25; \
	FMOVS (R7)(R14<<2), F26; FMOVS (R7)(R15<<2), F27

TEXT ·jointRows4(SB),NOSPLIT,$0-72
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD col+16(FP), R2
	MOVD val+24(FP), R3
	MOVD headers+32(FP), R4
	MOVD rows+40(FP), R5
	MOVD segments+48(FP), R6
	MOVD spans+56(FP), R19
	MOVD quads+64(FP), R20
	MOVD $·jointOrder<>(SB), R7
	VLD1 (R7), [V30.B16,V31.B16]
row:
	MOVD R0, R7
	MOVD R6, R8
	VEOR V0.B16, V0.B16, V0.B16
segment:
	MOVWU.P 4(R4), R9
	TBZ $31, R9, lists
span:
	MOVWU.P 4(R19), R10
	AND $65535, R10, R17
	ADD R17<<2, R7, R17
	LSR $16, R10, R16
	AND $32767, R16, R16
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
	TBZ $31, R10, span
lists:
	// Header low byte is the signed coefficient or zero for all singles.
	AND $0x7fffffff, R9, R9
	LSR $16, R9, R11
	CMP $24576, R11
	BGE folded
	MOVB R9, R16
	CBZ R16, singles
	LSR $8, R9, R10
	AND $255, R10, R10
	ADD $1, R10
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
singles:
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
folded:
	// Counts are stored directly or reflected at 32767. The first two
	// common positions share a short gap with the signed multiplier.
	AND $32767, R9, R11
	LSR $15, R9, R10
	AND $16383, R10, R10
	CMP $21848, R11
	BLS pair
	EOR $32767, R10, R10
	EOR $32767, R11, R11
pair:
	ADD $255, R10 // c-2
	MOVHU.P 2(R2), R12
	MOVHU.P 2(R2), R13
	LSR $8, R13, R16
	MOVB R16, R16
	AND $255, R13, R13
	ADD R12, R13, R13
	FMOVS (R7)(R12<<2), F24
	FMOVS (R7)(R13<<2), F25
	VDUP R16, V5.S4
	VEOR V1.B16, V1.B16, V1.B16
	WORD $0x0e381021 // SADDW V1.8H, V1.8H, V24.8B
	WORD $0x0e391021 // SADDW V1.8H, V1.8H, V25.8B
	VSSHLL $0, V1.H4, V1.S4
	WORD $0x4ea59420 // MLA V0.4S, V1.4S, V5.4S
	B chunk
