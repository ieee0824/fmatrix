//go:build arm64 && !purego && (!armprobe || plusprobe)

#include "textflag.h"

// Signed widening sums of two four-lane dictionary words.
#define PLUS_SUM0 WORD $0x0e640008 // SADDL V8.4S,V0.4H,V4.4H
#define PLUS_SUM1 WORD $0x0e650029 // SADDL V9.4S,V1.4H,V5.4H
#define PLUS_SUM2 WORD $0x0e66004a // SADDL V10.4S,V2.4H,V6.4H
#define PLUS_SUM3 WORD $0x0e67006b // SADDL V11.4S,V3.4H,V7.4H

// The left absolute address occupies 10 bits and the right operand
// uses a 6-bit displacement from the first raw right column.
#define PLUS_DIRECT(pos,l,r) \
	UBFX $pos,R10,$10,R13; UBFX $(pos+10),R10,$6,R14; \
	FMOVD (R2)(R13<<3),l; FMOVD (R23)(R14<<3),r

// Lookup holds the index among corrected left columns and the
// absolute index of the original right column. Only colored rows
// need this second level of indexing.
#define PLUS_COLOR(i,j) \
	AND $3,j,j; ADD i<<2,j,j; MOVHU (R5)(j<<1),R20; \
	AND $255,R20,i; ADD R12,i,i; LSR $8,R20,j; SUB R7,j,j

TEXT ·plusRowsAsm(SB),NOSPLIT,$0-88
	MOVD dst+0(FP),R0
	MOVD b+8(FP),R1
	MOVD work+16(FP),R2
	MOVD code+24(FP),R3
	MOVD tree+32(FP),R4
	MOVD lookup+40(FP),R5
	MOVD m+48(FP),R6
	MOVD left+56(FP),R7
	MOVD n+64(FP),R12
	MOVD count+72(FP),R10
	MOVD compact+80(FP),R11
	MOVD $56,R8
	ADD R7<<3,R2,R23

	// Widen the dedicated input columns without reading a color or
	// the byte immediately after the last input column.
	MOVD R2,R13
	MOVD R1,R14
	LSR $2,R12,R15
	CBZ R15,plusRawTail
plusRaw4:
	FMOVQ.P 16(R14),F0
	VSXTL V0.B8,V1.H8
	VSXTL2 V0.B16,V2.H8
	FSTPQ.P (F1,F2),32(R13)
	SUBS $1,R15
	BNE plusRaw4
plusRawTail:
	AND $3,R12,R15
	CBZ R15,plusTree
plusRaw1:
	FMOVS.P 4(R14),F0
	VSXTL V0.B8,V1.H8
	FMOVD.P F1,8(R13)
	SUBS $1,R15
	BNE plusRaw1

plusTree:
	CBZ R10,plusRows
	// One additional term per distinct (left,color) pair.
plusPairs:
	MOVBU 0(R4),R16
	MOVBU 1(R4),R17
	ADD $2,R4
	FMOVS (R1)(R16<<2),F0
	FMOVS (R1)(R17<<2),F1
	WORD $0x0e210000 // SADDL V0.8H,V0.8B,V1.8B
	FMOVD.P F0,8(R13)
	SUBS $1,R10
	BNE plusPairs

plusRows:
	CBNZ R11,plusCompact
	LSR $2,R6,R4
	CBZ R4,plusDirectTail
plusDirect4:
	MOVD.P 8(R3),R10
	PLUS_DIRECT(0,F0,F4)
	PLUS_DIRECT(16,F1,F5)
	PLUS_DIRECT(32,F2,F6)
	PLUS_DIRECT(48,F3,F7)
	PLUS_SUM0
	PLUS_SUM1
	PLUS_SUM2
	PLUS_SUM3
	FSTPQ.P (F8,F9),32(R0)
	FSTPQ.P (F10,F11),32(R0)
	SUBS $1,R4
	BNE plusDirect4
plusDirectTail:
	AND $3,R6,R6
	CBZ R6,plusDone
plusDirect1:
	MOVHU.P 2(R3),R10
	PLUS_DIRECT(0,F0,F4)
	PLUS_SUM0
	FMOVQ.P F8,16(R0)
	SUBS $1,R6
	BNE plusDirect1
	RET

plusCompact:
	// The common uncolored case already has relative right indices.
	LSR $1,R6,R4
	CBZ R4,plusCompactTail
plusCompact2:
	// Overlapping halfword loads cover exactly three bytes.
	MOVHU 0(R3),R10
	MOVHU 1(R3),R9
	ADD $3,R3
	AND $63,R10,R13
	UBFX $6,R10,$6,R14
	UBFX $4,R9,$6,R15
	LSR $10,R9,R16
	CMP R8,R14
	BHS plusColor0
plusLoad0:
	FMOVD (R2)(R13<<3),F0
	FMOVD (R23)(R14<<3),F4
	CMP R8,R16
	BHS plusColor1
plusLoad1:
	FMOVD (R2)(R15<<3),F1
	FMOVD (R23)(R16<<3),F5
	PLUS_SUM0
	PLUS_SUM1
	FSTPQ.P (F8,F9),32(R0)
	SUBS $1,R4
	BNE plusCompact2
plusCompactTail:
	TBZ $0,R6,plusDone
	MOVHU (R3),R10
	AND $63,R10,R13
	UBFX $6,R10,$6,R14
	CMP R8,R14
	BHS plusColorTail
plusLoadTail:
	FMOVD (R2)(R13<<3),F0
	FMOVD (R23)(R14<<3),F4
	PLUS_SUM0
	FMOVQ F8,(R0)
plusDone:
	RET

plusColor0:
	PLUS_COLOR(R13,R14)
	B plusLoad0
plusColor1:
	PLUS_COLOR(R15,R16)
	B plusLoad1
plusColorTail:
	PLUS_COLOR(R13,R14)
	B plusLoadTail
