//go:build !armprobe && !purego

#include "textflag.h"

// Each group has a signed column list, then (nappend, nchange, IDs...)
// per column. A negative column starts in the bias of every entry.
TEXT ·appendStates(SB),NOSPLIT,$0-48
	MOVD out+0(FP),R0
	MOVD b+8(FP),R1
	MOVD cols+16(FP),R2
	MOVD prog+24(FP),R3
	MOVD count+32(FP),R4
	MOVD R3,R5
	MOVD R2,R6
	ADD R4,R2,R7
	VEOR V0.B16,V0.B16,V0.B16
	VEOR V1.B16,V1.B16,V1.B16
bias:
	MOVBU.P 1(R6),R8
	TBZ $7,R8,next
	AND $127,R8,R8
	ADD R8<<2,R1,R9
	VLD1R (R9),[V2.S4]
	VSXTL V2.B8,V2.H8
	VADD V2.H4,V1.H4,V1.H4
next:
	CMP R6,R7
	BNE bias
	FMOVD F1,(R0)
	ADD $8,R0,R10
column:
	MOVBU.P 1(R2),R8
	MOVBU.P 1(R3),R11
	MOVBU.P 1(R3),R12
	AND $127,R8,R9
	ADD R9<<2,R1,R9
	VLD1R (R9),[V2.S4]
	VSXTL V2.B8,V2.H8
	TBZ $7,R8,positive
	VSUB V2.H4,V0.H4,V2.H4
positive:
	CBZ R11,corrections
split:
	MOVBU.P 1(R3),R13
	FMOVD (R0)(R13<<3),F3
	VADD V2.H4,V3.H4,V3.H4
	FMOVD.P F3,8(R10)
	SUBS $1,R11
	BNE split
corrections:
	CBZ R12,done
change:
	MOVBU.P 1(R3),R13
	FMOVD (R0)(R13<<3),F3
	VADD V2.H4,V3.H4,V3.H4
	FMOVD F3,(R0)(R13<<3)
	SUBS $1,R12
	BNE change
done:
	CMP R2,R7
	BNE column
	SUB R5,R3,R3
	MOVD R3,ret+40(FP)
	RET

#define EMITSTATE \
	VADD V9.H4,V8.H4,V8.H4; \
	VADD V12.H4,V11.H4,V11.H4; \
	VADD V10.H4,V8.H4,V8.H4; \
	VADD V13.H4,V11.H4,V11.H4; \
	VSXTL V8.H4,V8.S4; \
	VSXTL V11.H4,V11.S4; \
	FSTPQ (F8,F11),0(R0); \
	ADD $32,R0; \
	SUBS $1,R5

TEXT ·gatherStateBytes(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD src+8(FP),R1
	MOVD a+16(FP),R2
	MOVD b+24(FP),R3
	MOVD c+32(FP),R4
	MOVD pairs+40(FP),R5
gbytes:
	MOVBU 0(R1),R8
	MOVBU 3(R1),R11
	FMOVD (R2)(R8<<3),F8
	FMOVD (R2)(R11<<3),F11
	MOVBU 1(R1),R9
	MOVBU 4(R1),R12
	FMOVD (R3)(R9<<3),F9
	FMOVD (R3)(R12<<3),F12
	MOVBU 2(R1),R10
	MOVBU 5(R1),R13
	FMOVD (R4)(R10<<3),F10
	FMOVD (R4)(R13<<3),F13
	ADD $6,R1
	EMITSTATE
	BNE gbytes
	RET

// Independent widths in [0,8]. R14 holds the number of pending bits
// within the first input byte. Two consecutive rows use at most 48 bits.
TEXT ·gatherStates(SB),NOSPLIT,$0-72
	MOVD dst+0(FP),R0
	MOVD src+8(FP),R1
	MOVD a+16(FP),R2
	MOVD b+24(FP),R3
	MOVD c+32(FP),R4
	MOVD pairs+40(FP),R5
	MOVD x+48(FP),R6
	MOVD y+56(FP),R7
	MOVD z+64(FP),R15
	MOVD $1,R16
	LSL R6,R16,R19
	LSL R7,R16,R20
	LSL R15,R16,R21
	SUB $1,R19
	SUB $1,R20
	SUB $1,R21
	ADD R6,R7,R7
	ADD R7,R15,R15
	MOVD ZR,R14
gpacked:
	MOVD (R1),R16
	LSR R14,R16,R16
	ADD R15<<1,R14,R14
	ADD R14>>3,R1,R1
	AND $7,R14,R14
	LSR R15,R16,R17
	AND R19,R16,R8
	AND R19,R17,R11
	FMOVD (R2)(R8<<3),F8
	FMOVD (R2)(R11<<3),F11
	LSR R6,R16,R9
	LSR R6,R17,R12
	AND R20,R9,R9
	AND R20,R12,R12
	FMOVD (R3)(R9<<3),F9
	FMOVD (R3)(R12<<3),F12
	LSR R7,R16,R10
	LSR R7,R17,R13
	AND R21,R10,R10
	AND R21,R13,R13
	FMOVD (R4)(R10<<3),F10
	FMOVD (R4)(R13<<3),F13
	EMITSTATE
	BNE gpacked
	RET
