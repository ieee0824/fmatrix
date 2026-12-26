//go:build !purego && !armprobe

#include "textflag.h"

// Expand eight upper nibbles in parallel with recovery of the hidden
// mask bit. The table address depends only on the tag.
TEXT ·circleTenRows(SB),NOSPLIT,$0-48
	MOVD dst+0(FP), R0
	MOVD low+8(FP), R1
	MOVD tags+16(FP), R2
	MOVD high+24(FP), R3
	MOVD table+32(FP), R4
	MOVD rows+40(FP), R5
	MOVD $0x8040201008040201,R6
	VMOV R6,V20.D[0]
	VMOVI $15,V21.B8
row:
	MOVHU.P 2(R2),R6
	MOVD.P 8(R1),R7
	LSR $7,R6,R8
	FMOVS (R3)(R8<<2),F8
	AND $255,R7,R9
	UBFX $8,R7,$8,R10
	CMP R10,R9
	CSET HI,R11
	BFI $7,R11,$1,R6
	VMOV R7,V9.D[0]
	VDUP R6,V10.B8
	VUSHR $4,V8.B8,V11.B8
	VZIP1 V11.B8,V8.B8,V8.B8
	VAND V21.B8,V8.B8,V8.B8
	VCMTST V20.B8,V10.B8,V10.B8
	// -1 for a set bit, 0 otherwise. Twice the nibble minus
	// that byte is the high byte of the table index.
	VSHL $1,V8.B8,V8.B8
	VSUB V10.B8,V8.B8,V8.B8
	VZIP1 V8.B16,V9.B16,V12.B16
	VMOV V12.H[0],R8
	VMOV V12.H[1],R9
	VMOV V12.H[2],R10
	VMOV V12.H[3],R11
	FMOVD (R4)(R8<<3),F0
	FMOVD (R4)(R9<<3),F1
	FMOVD (R4)(R10<<3),F2
	FMOVD (R4)(R11<<3),F3
	VMOV V12.H[4],R12
	VMOV V12.H[5],R13
	VMOV V12.H[6],R14
	VMOV V12.H[7],R15
	FMOVD (R4)(R12<<3),F4
	FMOVD (R4)(R13<<3),F5
	FMOVD (R4)(R14<<3),F6
	FMOVD (R4)(R15<<3),F7
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V5.H4,V4.H4,V4.H4
	VADD V7.H4,V6.H4,V6.H4
	VADD V2.H4,V0.H4,V0.H4
	VADD V6.H4,V4.H4,V4.H4
	WORD $0x0e640000 // SADDL V0.4S,V0.4H,V4.4H
	VST1.P [V0.S4],16(R0)
	SUBS $1,R5
	BNE row
	RET
