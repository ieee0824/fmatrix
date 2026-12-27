//go:build !armprobe && !purego

#include "textflag.h"

// Each halfword starts with x and ends with y. Controls at R2 contain
// the lane priorities, packing shifts, select masks and byte shuffle.
TEXT ·adjacentPack(SB),NOSPLIT,$0-33
	MOVD dst+0(FP), R0
	MOVD cols+8(FP), R1
	MOVD control+16(FP), R2
	MOVD rows+24(FP), R3
	VLD1.P 64(R2), [V16.B16,V17.B16,V18.B16,V19.B16]
	MOVD $255,R4
	VDUP R4,V20.H8
	MOVD $31,R4
	VDUP R4,V21.H8
	MOVD $63,R4
	VDUP R4,V22.H8
	MOVD $464,R4
	VDUP R4,V23.H8
	MOVD $960,R4
	VDUP R4,V24.H8
	MOVD $1984,R4
	VDUP R4,V25.H8
	MOVD $64,R4
	VDUP R4,V26.H8
	MOVD $1,R4
	VDUP R4,V27.H8
	VMOVI $128,V28.B16
	VEOR V29.B16,V29.B16,V29.B16
pack:
	VLD1.P 16(R1),[V0.B16]
	VEXT $1,V28.B16,V0.B16,V1.B16
	VCMHS V1.B16,V0.B16,V2.B16
	VORR V2.B16,V29.B16,V29.B16
	VAND V20.B16,V0.B16,V3.B16
	VUSHR $8,V0.H8,V4.H8
	VEOR V3.B16,V4.B16,V5.B16
	VSHL $3,V5.H8,V6.H8
	VORR V16.B16,V6.B16,V6.B16
	WORD $0x6e71a8c7 // UMINV H7,V6.8H
	WORD $0x6e70a8c8 // UMAXV H8,V6.8H
	// Compute all three possible rank biases on eight lanes.
	VAND V21.B16,V4.B16,V0.B16
	VUSHR $5,V4.H8,V1.H8
	VUSHR $6,V4.H8,V2.H8
	VSUB V27.H8,V0.H8,V9.H8
	VMUL V0.H8,V9.H8,V9.H8
	VMUL V23.H8,V1.H8,V1.H8
	VMUL V24.H8,V2.H8,V2.H8
	VMOV V7.H[0],R4
	VMOV V8.H[0],R5
	AND $7,R4
	AND $7,R5
	ORR R4<<3,R5
	ADD R5<<4,R2,R6
	VLD1 (R6),[V14.B16]
	VUSHR $1,V9.H8,V9.H8
	VADD V1.H8,V9.H8,V9.H8
	VSHL $5,V0.H8,V10.H8
	VADD V25.H8,V2.H8,V2.H8
	VADD V2.H8,V10.H8,V10.H8
	VSHL $6,V4.H8,V11.H8
	VSUB V26.H8,V11.H8,V11.H8
	VCMHI V21.H8,V5.H8,V12.H8
	VCMHI V22.H8,V5.H8,V13.H8
	VBSL V9.B16,V10.B16,V12.B16
	VBSL V12.B16,V11.B16,V13.B16
	VADD V3.H8,V13.H8,V13.H8
	// Short and long first, followed by the other six in input order.
	VTBL V14.B16,[V13.B16],V15.B16
	VUSHL V17.S4,V15.S4,V2.S4
	VBIT V18.B16,V2.B16,V15.B16
	VTBL V19.B16,[V15.B16],V14.B16
	FMOVD.P F14,8(R0)
	VMOV V14.S[2],R4
	MOVW.P R4,4(R0)
	SUBS $1,R3
	BNE pack
	// Table indices above are always in 0..63, including for invalid
	// input. At least one invalid byte leaves a nonzero reduction.
	VADDV V29.B16,V29
	VMOV V29.B[0],R4
	CMP $0,R4
	CSET EQ,R4
	MOVB R4,ok+32(FP)
	RET

// For a row at address r, load [r,r+8) and [r+4,r+12). Each field
// fits one of these registers. The two-row variants use the same loads.
// V0..V7 represent row A, V8..V15 row B.
#define A0 \
	UBFX $0,R4,$11,R8; UBFX $11,R4,$13,R9; UBFX $24,R4,$12,R10; UBFX $36,R4,$12,R11; \
	FMOVD (R2)(R8<<3),F0; FMOVD (R2)(R9<<3),F1; FMOVD (R2)(R10<<3),F2; FMOVD (R2)(R11<<3),F3
#define A1 \
	UBFX $16,R5,$12,R8; UBFX $28,R5,$12,R9; UBFX $40,R5,$12,R10; LSR $52,R5,R11; \
	FMOVD (R2)(R8<<3),F4; FMOVD (R2)(R9<<3),F5; FMOVD (R2)(R10<<3),F6; FMOVD (R2)(R11<<3),F7
#define B0 \
	UBFX $0,R6,$11,R12; UBFX $11,R6,$13,R13; UBFX $24,R6,$12,R14; UBFX $36,R6,$12,R15; \
	FMOVD (R2)(R12<<3),F8; FMOVD (R2)(R13<<3),F9; FMOVD (R2)(R14<<3),F10; FMOVD (R2)(R15<<3),F11
#define B1 \
	UBFX $16,R7,$12,R12; UBFX $28,R7,$12,R13; UBFX $40,R7,$12,R14; LSR $52,R7,R15; \
	FMOVD (R2)(R12<<3),F12; FMOVD (R2)(R13<<3),F13; FMOVD (R2)(R14<<3),F14; FMOVD (R2)(R15<<3),F15
#define SUMA0 \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; VADD V2.H4,V0.H4,V0.H4
#define SUMA1 \
	VADD V5.H4,V4.H4,V4.H4; VADD V7.H4,V6.H4,V6.H4; VADD V6.H4,V4.H4,V4.H4
#define SUMB0 \
	VADD V9.H4,V8.H4,V8.H4; VADD V11.H4,V10.H4,V10.H4; VADD V10.H4,V8.H4,V8.H4
#define SUMB1 \
	VADD V13.H4,V12.H4,V12.H4; VADD V15.H4,V14.H4,V14.H4; VADD V14.H4,V12.H4,V12.H4
// SADDL widens the last two partial sums before their final add.
#define OUTA \
	WORD $0x0e640000; VST1.P [V0.S4],16(R0)
#define OUTB \
	WORD $0x0e6c0108; VST1.P [V8.S4],16(R0)
#define LOAD2 \
	MOVD 4(R1),R5; MOVD 12(R1),R6; MOVD 16(R1),R7; MOVD.P 24(R1),R4

TEXT ·adjacentRows(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD schedule+32(FP),R16
	CBZ R16,one
	LSR $1,R3,R17
	CBZ R17,one
	CMP $2,R16
	BEQ interleave
two:
	LOAD2
	A0
	A1
	SUMA0
	SUMA1
	OUTA
	B0
	B1
	SUMB0
	SUMB1
	OUTB
	SUBS $1,R17
	BNE two
	B tail
interleave:
	LOAD2
	A0
	B0
	A1
	SUMA0
	B1
	SUMB0
	SUMA1
	OUTA
	SUMB1
	OUTB
	SUBS $1,R17
	BNE interleave
tail:
	TBZ $0,R3,done
	MOVD $1,R3
one:
	MOVD 4(R1),R5
	MOVD.P 12(R1),R4
	A0
	A1
	SUMA0
	SUMA1
	OUTA
	SUBS $1,R3
	BNE one
done:
	RET
