//go:build !armprobe && !purego

#include "textflag.h"

// Double the prefix by adding one row of B to every previous
// subset. The full-vector loops also add zero to the new singleton.
TEXT ·subsetBlock(SB),NOSPLIT,$0-24
	MOVD out+0(FP),R0
	MOVD b+8(FP),R1
	MOVD width+16(FP),R2
	MOVD R0,R3
	MOVD.P ZR,8(R0)
	FMOVS.P 4(R1),F0
	VSXTL V0.B8,V0.H8
	FMOVD.P F0,8(R0)
	VLD1R.P 4(R1),[V0.S4]
	VSXTL V0.B8,V0.H8
	VLD1 (R3),[V1.H8]
	VADD V0.H8,V1.H8,V1.H8
	VST1.P [V1.H8],16(R0)
	SUB $2,R2
	MOVD $4,R4
double:
	VLD1R.P 4(R1),[V0.S4]
	VSXTL V0.B8,V0.H8
	MOVD R3,R5
	MOVD R4,R6
repeat:
	VLD1.P 32(R5),[V1.H8,V2.H8]
	VADD V0.H8,V1.H8,V1.H8
	VADD V0.H8,V2.H8,V2.H8
	VST1.P [V1.H8,V2.H8],32(R0)
	SUBS $4,R6
	BNE repeat
	LSL $1,R4,R4
	SUBS $1,R2
	BNE double
	RET

// For each valid head (the first selected bit is mandatory), add
// the nonempty tail masks in increasing order. k is in [2,6].
TEXT ·subsetEnds(SB),NOSPLIT,$0-40
	MOVD out+0(FP),R0
	MOVD head+8(FP),R1
	MOVD tail+16(FP),R2
	MOVD width+24(FP),R3
	MOVD k+32(FP),R4
	MOVD $8,R5
	LSL R3,R5,R3
	LSL R4,R5,R4
	ADD R1,R3,R6
extend:
	LSR $1,R3
	LSR $1,R4
	ADD R3,R1,R7
head:
	FMOVD (R7),F0
	MOVD $8,R8
tail:
	FMOVD (R2)(R8),F1
	VADD V0.H4,V1.H4,V2.H4
	FMOVD.P F2,8(R0)
	ADD $8,R8
	CMP R4,R8
	BLT tail
	ADD R3<<1,R7
	CMP R6,R7
	BLT head
	CMP $16,R4
	BGT extend
	RET

// Expand the 25 low bits into equally spaced additive fields.
// The 7 high bits point to all bases, including one variable bit.
#define DESCRIPTOR \
	MOVWU.P 4(R1),R6; LSR $25,R6,R7; MOVD (R3)(R7<<3),R7
#define FOUR(value) \
	AND $4095,value,R8; UBFX $12,value,$12,R9; UBFX $24,value,$12,R10; UBFX $36,value,$12,R11; \
	FMOVD (R2)(R8<<3),F0; FMOVD (R2)(R9<<3),F1; FMOVD (R2)(R10<<3),F2; FMOVD (R2)(R11<<3),F3
#define SUM4 \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; WORD $0x0e620000; VST1.P [V0.S4],16(R0)

TEXT ·foldRows(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD desc+24(FP),R3
	MOVD rows+32(FP),R4
	MOVD q+40(FP),R5
	CBZ R5,block
	CMP $6,R5
	BEQ ranks
	CMP $4,R5
	BLT three
	BGT five
four:
	DESCRIPTOR
	AND $127,R6,R8
	UBFX $7,R6,$7,R9
	UBFX $14,R6,$6,R10
	UBFX $20,R6,$5,R11
	ORR R9<<12,R8
	ORR R11<<12,R10
	ORR R10<<24,R8
	ADD R8,R7
	FOUR(R7)
	SUM4
	SUBS $1,R4
	BNE four
	RET
three:
	DESCRIPTOR
	AND $511,R6,R8
	UBFX $9,R6,$9,R9
	UBFX $18,R6,$7,R10
	ORR R9<<14,R8
	ORR R10<<28,R8
	ADD R8,R7
	AND $16383,R7,R8
	UBFX $14,R7,$14,R9
	LSR $28,R7,R10
	FMOVD (R2)(R8<<3),F0
	FMOVD (R2)(R9<<3),F1
	FMOVD (R2)(R10<<3),F2
	VADD V1.H4,V0.H4,V0.H4
	WORD $0x0e620000
	VST1.P [V0.S4],16(R0)
	SUBS $1,R4
	BNE three
	RET
five:
	DESCRIPTOR
	AND $63,R6,R8
	UBFX $6,R6,$5,R9
	UBFX $11,R6,$5,R10
	UBFX $16,R6,$5,R11
	UBFX $21,R6,$4,R12
	ORR R9<<11,R8
	ORR R11<<11,R10
	ORR R10<<22,R8
	ORR R12<<44,R8
	ADD R8,R7
	AND $2047,R7,R8
	UBFX $11,R7,$11,R9
	UBFX $22,R7,$11,R10
	UBFX $33,R7,$11,R11
	LSR $44,R7,R12
	FMOVD (R2)(R8<<3),F0
	FMOVD (R2)(R9<<3),F1
	FMOVD (R2)(R10<<3),F2
	FMOVD (R2)(R11<<3),F3
	FMOVD (R2)(R12<<3),F4
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V4.H4,V0.H4,V0.H4
	WORD $0x0e620000
	VST1.P [V0.S4],16(R0)
	SUBS $1,R4
	BNE five
	RET
ranks:
	LSR $1,R4,R12
	CBZ R12,last
two:
	MOVD 4(R1),R7
	MOVD.P 12(R1),R6
	LSR $16,R7,R7
	FOUR(R6)
	SUM4
	FOUR(R7)
	SUM4
	SUBS $1,R12
	BNE two
last:
	TBZ $0,R4,done
	MOVWU (R1),R6
	MOVHU 4(R1),R7
	ORR R7<<32,R6
	FOUR(R6)
	SUM4
done:
	RET
block:
	MOVWU.P 4(R1),R6
	LSR $24,R6,R7
	AND $0xffffff,R6
	AND $7,R7,R8
	LSL R8,R6,R6
	LSR $3,R7
	ADD $1,R7,R9
	ADD $2,R7,R10
	ADD $3,R7,R11
	AND $255,R6,R8
	ORR R7<<8,R8
	UBFX $8,R6,$8,R12
	AND $15,R9
	ORR R9<<8,R12,R9
	UBFX $16,R6,$8,R12
	AND $15,R10
	ORR R10<<8,R12,R10
	UBFX $24,R6,$8,R12
	AND $15,R11
	ORR R11<<8,R12,R11
	FMOVD (R2)(R8<<3),F0
	FMOVD (R2)(R9<<3),F1
	FMOVD (R2)(R10<<3),F2
	FMOVD (R2)(R11<<3),F3
	SUM4
	SUBS $1,R4
	BNE block
	RET
