//go:build !armprobe && !purego

#include "textflag.h"

// Bring each used low mask into order exactly once. One command
// broadcasts a single high mask over a contiguous slice of that order.
// There is no masked or speculative overread, including odd tails.
TEXT ·runFill(SB),NOSPLIT,$0-64
	MOVD out+0(FP),R0
	MOVD low+8(FP),R1
	MOVD high+16(FP),R2
	MOVD ordered+24(FP),R3
	MOVD order+32(FP),R4
	MOVD n+40(FP),R5
	MOVD cmd+48(FP),R6
	MOVD count+56(FP),R7
	MOVD R3,R8
	CMP $4,R5
	BLT lowTail
lowBlock:
	MOVBU (R4),R9
	MOVBU 1(R4),R10
	MOVBU 2(R4),R11
	MOVBU 3(R4),R12
	ADD $4,R4
	FMOVD (R1)(R9<<3),F0
	FMOVD (R1)(R10<<3),F1
	FMOVD (R1)(R11<<3),F2
	FMOVD (R1)(R12<<3),F3
	FSTPD.P (F0,F1),16(R8)
	FSTPD.P (F2,F3),16(R8)
	SUB $4,R5
	CMP $4,R5
	BGE lowBlock
lowTail:
	CBZ R5,span
lowOne:
	MOVBU.P 1(R4),R9
	FMOVD (R1)(R9<<3),F0
	FMOVD.P F0,8(R8)
	SUBS $1,R5
	BNE lowOne
span:
	MOVWU.P 4(R6),R1
	AND $255,R1,R4
	UBFX $8,R1,$8,R5
	LSR $16,R1,R8
	ADD R4<<3,R3,R4
	ADD R8<<3,R2,R8
	VLD1R (R8),[V0.D2]
	CMP $8,R5
	BLT four
block:
	VLD1.P 64(R4),[V1.H8,V2.H8,V3.H8,V4.H8]
	VADD V0.H8,V1.H8,V1.H8
	VADD V0.H8,V2.H8,V2.H8
	VADD V0.H8,V3.H8,V3.H8
	VADD V0.H8,V4.H8,V4.H8
	VST1.P [V1.H8,V2.H8,V3.H8,V4.H8],64(R0)
	SUB $8,R5
	CMP $8,R5
	BGE block
four:
	TBZ $2,R5,two
	VLD1.P 32(R4),[V1.H8,V2.H8]
	VADD V0.H8,V1.H8,V1.H8
	VADD V0.H8,V2.H8,V2.H8
	VST1.P [V1.H8,V2.H8],32(R0)
two:
	TBZ $1,R5,one
	VLD1.P 16(R4),[V1.H8]
	VADD V0.H8,V1.H8,V1.H8
	VST1.P [V1.H8],16(R0)
one:
	TBZ $0,R5,next
	FMOVD (R4),F1
	VADD V0.H4,V1.H4,V1.H4
	FMOVD.P F1,8(R0)
next:
	SUBS $1,R7
	BNE span
	RET
