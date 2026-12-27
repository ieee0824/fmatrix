//go:build arm.6 && armprobe && repairprobe && !purego

#include "textflag.h"

// Bits 16..23 add a column and bits 24..31 subtract one. A skip
// marker adds and subtracts column zero, which is also exact.
TEXT ·correctSwaps(SB),NOSPLIT,$0-16
	MOVW dst+0(FP),R0
	MOVW b+4(FP),R1
	MOVW patch+8(FP),R2
	MOVW count+12(FP),R3
swap:
	MOVW.P 4(R2),R4
	WORD $0xe6ff5074 // uxth r5,r4
	ADD R5<<4,R0
	MOVW R4<<8,R5
	MOVW R5>>24,R5
	MOVW R4>>24,R6
	MOVW R5<<2(R1),R5
	MOVW R6<<2(R1),R6
	WORD $0xe68f7076 // sxtb16 r7,r6
	WORD $0xe68f8476 // sxtb16 r8,r6,ror #8
	WORD $0xe68f9075 // sxtb16 r9,r5
	WORD $0xe68fc475 // sxtb16 r12,r5,ror #8
	WORD $0xe6197f77 // ssub16 r7,r9,r7
	WORD $0xe61c8f78 // ssub16 r8,r12,r8
	MOVM.IA (R0),[R4-R6,R9]
	WORD $0xe6b44077 // sxtah r4,r4,r7
	WORD $0xe6b55078 // sxtah r5,r5,r8
	ADD R7->16,R6
	ADD R8->16,R9
	MOVM.IA.W [R4-R6,R9],(R0)
	SUB.S $1,R3
	BNE swap
	RET

// The four integer sums are kept as two pairs of signed halfwords.
// Position bytes may be unaligned. An aligned right side is required.
#define POINT MOVBU.P 1(R2),R5; MOVW R5<<2(R1),R6
#define ADDCOL POINT; WORD $0xe6888076; WORD $0xe6899476
#define FIVE ADDCOL; ADDCOL; ADDCOL; ADDCOL; ADDCOL
TEXT ·scatter16(SB),NOSPLIT,$0-20
	MOVW dst+0(FP),R0
	MOVW b+4(FP),R1
	MOVW positions+8(FP),R2
	MOVW rows+12(FP),R3
	MOVW count+16(FP),R12
rewrite:
	MOVW.P 4(R3),R4
	ADD R4<<4,R0,R4
	POINT
	WORD $0xe68f8076 // sxtb16 r8,r6
	WORD $0xe68f9476 // sxtb16 r9,r6,ror #8
	FIVE
	FIVE
	FIVE
	WORD $0xe6bf5078 // sxth r5,r8
	WORD $0xe6bf6079 // sxth r6,r9
	MOVW R8->16,R7
	MOVW R9->16,R8
	MOVM.IA [R5-R8],(R4)
	SUB.S $1,R12
	BNE rewrite
	RET

// Re-pack the main answer, add in the halfword ring, then extend.
// Adding a signed correction directly to int32 can get the carry wrong.
TEXT ·correctResiduals(SB),NOSPLIT,$0-16
	MOVW dst+0(FP),R0
	MOVW w+4(FP),R1
	MOVW patch+8(FP),R2
	MOVW count+12(FP),R3
residual:
	MOVW.P 4(R2),R4
	WORD $0xe6ff5074 // uxth r5,r4
	ADD R5<<4,R0
	MOVW R4>>16,R5
	ADD R5<<3,R1,R5
	MOVM.IA (R5),[R8,R9]
	MOVM.IA (R0),[R4-R7]
	WORD $0xe6844815 // pkhbt r4,r4,r5,lsl #16
	WORD $0xe6866817 // pkhbt r6,r6,r7,lsl #16
	WORD $0xe6144f18 // sadd16 r4,r4,r8
	WORD $0xe6166f19 // sadd16 r6,r6,r9
	MOVW R4->16,R5
	MOVW R6->16,R7
	WORD $0xe6bf4074 // sxth r4,r4
	WORD $0xe6bf6076 // sxth r6,r6
	MOVM.IA.W [R4-R7],(R0)
	SUB.S $1,R3
	BNE residual
	RET
