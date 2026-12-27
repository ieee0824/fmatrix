//go:build arm64 && !purego && (!armprobe || paintprobe)

#include "textflag.h"

// R13 and R14 are the next corrected word addresses on the two sides.
// Select one into R20, advancing only that side. R16 is a column number.
#define PAINT_NEXT \
	ADD $8,R13,R21; ADD $8,R14,R22; \
	CMP R7,R16; CSEL LO,R13,R14,R20; \
	CSEL LO,R21,R13,R13; CSEL LO,R14,R22,R14

// Signed widening sums of two four-lane dictionary words.
#define PAINT_SUM0 WORD $0x0e640008 // SADDL V8.4S,V0.4H,V4.4H
#define PAINT_SUM1 WORD $0x0e650029 // SADDL V9.4S,V1.4H,V5.4H
#define PAINT_SUM2 WORD $0x0e66004a // SADDL V10.4S,V2.4H,V6.4H
#define PAINT_SUM3 WORD $0x0e67006b // SADDL V11.4S,V3.4H,V7.4H

#define PAINT_DIRECT(pos,l,r) \
	UBFX $pos,R10,$8,R13; UBFX $(pos+8),R10,$8,R14; \
	FMOVD (R2)(R13<<3),l; FMOVD (R2)(R14<<3),r

// For a colored row the left field is a discovery number; the
// right field selects a neighbor in that left vertex's own list.
// Convert its absolute address to an index relative to R23.
#define PAINT_COLOR(i,j) \
	SUB R8,j,j; MADD R11,j,i,j; ADD R12,i,i; \
	MOVBU (R5)(j),j; SUB R7,j,j

TEXT ·paintARM64(SB),NOSPLIT,$0-96
	MOVD dst+0(FP),R0
	MOVD b+8(FP),R1
	MOVD work+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD tree+32(FP),R4
	MOVD lookup+40(FP),R5
	MOVD m+48(FP),R6
	MOVD left+56(FP),R7
	MOVD right+64(FP),R8
	MOVD active+72(FP),R9
	MOVD treeBytes+80(FP),R10
	MOVD degree+88(FP),R11
	ADD R8,R7,R12

	// Widen the dedicated input columns without reading a color or
	// the byte immediately after the last input column.
	MOVD R2,R13
	MOVD R1,R14
	LSR $2,R12,R15
	CBZ R15,paintRawTail
paintRaw4:
	FMOVQ.P 16(R14),F0
	VSXTL V0.B8,V1.H8
	VSXTL2 V0.B16,V2.H8
	FSTPQ.P (F1,F2),32(R13)
	SUBS $1,R15
	BNE paintRaw4
paintRawTail:
	AND $3,R12,R15
	CBZ R15,paintTree
paintRaw1:
	FMOVS.P 4(R14),F0
	VSXTL V0.B8,V1.H8
	FMOVD.P F1,8(R13)
	SUBS $1,R15
	BNE paintRaw1

paintTree:
	CBZ R10,paintRows
	ADD R4,R10,R10
	ADD R9<<3,R13,R14
	MOVD R4,R15
	// D[child] = B[color] - D[parent]. A root contributes zero.
paintDelta:
	MOVBU 0(R15),R16
	MOVBU 1(R15),R17
	MOVBU 2(R15),R19
	ADD $3,R15
	FMOVS (R1)(R19<<2),F0
	PAINT_NEXT
	VSXTL V0.B8,V0.H8
	CMP $255,R17
	BEQ paintDeltaStore
	FMOVD (R2)(R17<<3),F1
	VSUB V1.H4,V0.H4,V0.H4
paintDeltaStore:
	FMOVD F0,(R20)
	CMP R10,R15
	BLO paintDelta

	// No child needs a bare correction any more.
	ADD R12<<3,R2,R13
	ADD R9<<3,R13,R14
	MOVD R4,R15
paintAddRaw:
	MOVBU.P 3(R15),R16
	FMOVD (R2)(R16<<3),F0
	PAINT_NEXT
	FMOVD (R20),F1
	VADD V1.H4,V0.H4,V0.H4
	FMOVD F0,(R20)
	CMP R10,R15
	BLO paintAddRaw

paintRows:
	TBZ $63,R11,paintCompact
	LSR $2,R6,R4
	CBZ R4,paintDirectTail
paintDirect4:
	MOVD.P 8(R3),R10
	PAINT_DIRECT(0,F0,F4)
	PAINT_DIRECT(16,F1,F5)
	PAINT_DIRECT(32,F2,F6)
	PAINT_DIRECT(48,F3,F7)
	PAINT_SUM0
	PAINT_SUM1
	PAINT_SUM2
	PAINT_SUM3
	FSTPQ.P (F8,F9),32(R0)
	FSTPQ.P (F10,F11),32(R0)
	SUBS $1,R4
	BNE paintDirect4
paintDirectTail:
	AND $3,R6,R6
	CBZ R6,paintDone
paintDirect1:
	MOVBU 0(R3),R13
	MOVBU 1(R3),R14
	ADD $2,R3
	FMOVD (R2)(R13<<3),F0
	FMOVD (R2)(R14<<3),F4
	PAINT_SUM0
	FMOVQ.P F8,16(R0)
	SUBS $1,R6
	BNE paintDirect1
	RET

paintCompact:
	// The common uncolored case already has relative right indices.
	ADD R7<<3,R2,R23
	LSR $1,R6,R4
	CBZ R4,paintCompactTail
paintCompact2:
	// Overlapping halfword loads cover exactly three bytes.
	MOVHU 0(R3),R10
	MOVHU 1(R3),R9
	ADD $3,R3
	AND $63,R10,R13
	UBFX $6,R10,$6,R14
	UBFX $4,R9,$6,R15
	LSR $10,R9,R16
	CMP R8,R14
	BHS paintColor0
paintLoad0:
	FMOVD (R2)(R13<<3),F0
	FMOVD (R23)(R14<<3),F4
	CMP R8,R16
	BHS paintColor1
paintLoad1:
	FMOVD (R2)(R15<<3),F1
	FMOVD (R23)(R16<<3),F5
	PAINT_SUM0
	PAINT_SUM1
	FSTPQ.P (F8,F9),32(R0)
	SUBS $1,R4
	BNE paintCompact2
paintCompactTail:
	TBZ $0,R6,paintDone
	MOVHU (R3),R10
	AND $63,R10,R13
	UBFX $6,R10,$6,R14
	CMP R8,R14
	BHS paintColorTail
paintLoadTail:
	FMOVD (R2)(R13<<3),F0
	FMOVD (R23)(R14<<3),F4
	PAINT_SUM0
	FMOVQ F8,(R0)
paintDone:
	RET

paintColor0:
	PAINT_COLOR(R13,R14)
	B paintLoad0
paintColor1:
	PAINT_COLOR(R15,R16)
	B paintLoad1
paintColorTail:
	PAINT_COLOR(R13,R14)
	B paintLoadTail
