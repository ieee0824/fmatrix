//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// R1 is a signed coefficient. R8 holds columns 0,2 and R9 holds 1,3.
// SMLABB and SMLABT multiply a signed halfword in each register.
#define SCALE4 \
	WORD $0xe1044881; WORD $0xe1055981; WORD $0xe10668c1; WORD $0xe10779c1

// LDR R11,[R0,R11,LSL #2] loads the original four signed bytes.
// SXTAB16 with rotations 0 and 8 adds two bytes to each pair of
// independent signed 16-bit sums. A chunk contains at most 256 rows.
#define COMMON1 \
	MOVHU.P 2(R2), R11; WORD $0xe790b10b; \
	WORD $0xe688807b; WORD $0xe689947b
#define DIRECT1 \
	MOVHU.P 2(R2), R11; MOVB.P 1(R3), R1; WORD $0xe790b10b; \
	WORD $0xe68f807b; WORD $0xe68f947b; SCALE4

// Pack two raw 4-byte rows into four signed halfword pairs. A successful
// column load always fits in this segment, even at an unaligned span.
#define PACK_DOT \
	WORD $0xe6879818; WORD $0xe688b857; \
	WORD $0xe68f7079; WORD $0xe68f8479; \
	WORD $0xe68f907b; WORD $0xe68fb47b; \
	WORD $0xe703371e; WORD $0xe704481e; WORD $0xe705591e; WORD $0xe7066b1e

TEXT ·jointRows4(SB),NOSPLIT,$52-36
	MOVW dst+4(FP), R8
	MOVW R8, out-4(SP)
	MOVW rows+20(FP), R9
	ADD R9<<4, R8, R9
	MOVW R9, end-8(SP)
	MOVW col+8(FP), R2
	MOVW val+12(FP), R3
	MOVW headers+16(FP), R1
	MOVW spans+28(FP), R8
	MOVW R8, nextSpan-44(SP)
	MOVW quads+32(FP), R8
	MOVW R8, nextQuad-48(SP)
row:
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	MOVW b+0(FP), R0
	MOVW segments+24(FP), R8
	MOVW R8, left-12(SP)
segment:
	MOVW.P 4(R1), R11
	MOVW R1, head-16(SP)
	CMP $0, R11
	BLT spans
lists:
	MOVW R11<<1, R12
	MOVW R12>>17, R12
	CMP $24576, R12
	BGE folded
	MOVW R11<<24, R1
	MOVW R1->24, R1
	CMP $0, R1
	BEQ singles
	MOVW R11<<16, R14
	MOVW R14>>24, R14
	ADD $1, R14
common:
	MOVW R12, explicit-20(SP)
chunk:
	CMP $256, R14
	MOVW.LS $0, R11
	SUB.HI $256, R14, R11
	MOVW.HI $256, R14
	MOVW R11, todo-24(SP)
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R14
	BLT tail
four:
	COMMON1
	COMMON1
	COMMON1
	COMMON1
	SUB.S $4, R14
	BGE four
tail:
	ADD.S $4, R14
	BEQ scale
one:
	COMMON1
	SUB.S $1, R14
	BNE one
scale:
	SCALE4
	MOVW todo-24(SP), R14
	CMP $0, R14
	BNE chunk
	MOVW explicit-20(SP), R12
singles:
	CMP $0, R12
	BEQ advance
exceptions:
	SUB.S $4, R12
	BLT remaining
blocks:
	DIRECT1
	DIRECT1
	DIRECT1
	DIRECT1
	SUB.S $4, R12
	BGE blocks
remaining:
	ADD.S $4, R12
	BEQ advance
single:
	DIRECT1
	SUB.S $1, R12
	BNE single
advance:
	MOVW head-16(SP), R1
	MOVW left-12(SP), R8
	ADD $262144, R0
	SUB.S $1, R8
	MOVW R8, left-12(SP)
	BNE segment
	MOVW out-4(SP), R8
	MOVM.IA.W [R4-R7], (R8)
	MOVW R8, out-4(SP)
	MOVW end-8(SP), R9
	CMP R8, R9
	BNE row
	RET
folded:
	MOVW R11<<3, R14
	MOVW R14>>18, R14
	MOVW R11<<17, R12
	MOVW R12>>17, R12
	CMP $21848, R12
	BLS pair
	MOVW $32767, R11
	EOR R11, R14
	EOR R11, R12
pair:
	// The value lives next to an 8-bit gap. Process these two terms
	// together, then use chunks of at most 256 for the rest.
	ADD $255, R14
	MOVHU.P 2(R2), R11
	MOVHU.P 2(R2), R9
	MOVW R9<<16, R1
	MOVW R1->24, R1
	AND $255, R9
	ADD R11, R9
	MOVW R9, scratch-52(SP)
	WORD $0xe790b10b
	WORD $0xe68f807b
	WORD $0xe68f947b
	MOVW scratch-52(SP), R11
	WORD $0xe790b10b
	WORD $0xe688807b
	WORD $0xe689947b
	SCALE4
	B common
spans:
	// Shift the four accumulators down by one register so that the
	// contiguous loop has the same allocation as FlexSpan4.
	MOVW R11, fields-28(SP)
	MOVW R0, base-32(SP)
	MOVW R2, cols-36(SP)
	MOVW R3, vals-40(SP)
	MOVW R4, R3
	MOVW R5, R4
	MOVW R6, R5
	MOVW R7, R6
	MOVW nextQuad-48(SP), R1
span:
	MOVW nextSpan-44(SP), R7
	MOVW.P 4(R7), R8
	MOVW R7, nextSpan-44(SP)
	MOVW R8, scratch-52(SP)
	MOVW R8<<1, R2
	MOVW R2>>17, R2
	MOVW R8<<16, R8
	MOVW base-32(SP), R0
	ADD R8>>14, R0, R0
quad:
	MOVW.P 4(R1), R12
	MOVW (R0), R7
	MOVW 8(R0), R8
	WORD $0xe68fe07c // SXTB16 R14,R12
	PACK_DOT
	MOVW 4(R0), R7
	MOVW 12(R0), R8
	WORD $0xe68fe47c // SXTB16 R14,R12,ROR #8
	PACK_DOT
	ADD $16, R0
	SUB.S $1, R2
	BNE quad
	MOVW scratch-52(SP), R9
	CMP $0, R9
	BGE span
	MOVW R1, nextQuad-48(SP)
	MOVW R6, R7
	MOVW R5, R6
	MOVW R4, R5
	MOVW R3, R4
	MOVW vals-40(SP), R3
	MOVW cols-36(SP), R2
	MOVW base-32(SP), R0
	MOVW fields-28(SP), R11
	B lists
