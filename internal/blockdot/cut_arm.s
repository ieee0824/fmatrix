//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// SXTAB16, with rotations 0 and 8, adds columns 0,2 to R8 and
// columns 1,3 to R9. Each partial sum covers at most 256 B rows.
#define CUT_ADD6 \
	WORD $0xe6888076; WORD $0xe6899476
#define CUT_ADD7 \
	WORD $0xe6888077; WORD $0xe6899477

// func cutMul4(b *int8, dst *int32, size, positions, refs *uint16,
//     headers, work *uint32, d, groups int)
// The stack frame saves LR so that R14 can count the groups.
TEXT ·cutMul4(SB),NOSPLIT,$4-36
	MOVW d+28(FP), R4
	CMP $0, R4
	BEQ apply
	MOVW b+0(FP), R0
	MOVW size+8(FP), R1
	MOVW positions+12(FP), R2
	MOVW work+24(FP), R3
build:
	// Every nonempty cut provides a first row. SXTB16 seeds the sums.
	MOVHU.P 2(R2), R6
	MOVHU.P 2(R1), R5
	WORD $0xe7906106 // LDR R6,[R0,R6,LSL #2]
	SUB.S $1, R5
	WORD $0xe68f8076 // SXTB16 R8,R6
	WORD $0xe68f9476 // SXTB16 R9,R6,ROR #8
	BEQ save
	// Two independent gathers per iteration. No speculative tail loads.
	SUB.S $2, R5
	BLT tail
pair:
	MOVHU.P 2(R2), R6
	MOVHU.P 2(R2), R7
	WORD $0xe7906106 // LDR R6,[R0,R6,LSL #2]
	WORD $0xe7907107 // LDR R7,[R0,R7,LSL #2]
	SUB.S $2, R5
	CUT_ADD6
	CUT_ADD7
	BGE pair
tail:
	TST $1, R5
	BEQ save
	MOVHU.P 2(R2), R6
	WORD $0xe7906106
	CUT_ADD6
save:
	MOVM.IA.W [R8,R9], (R3)
	SUB.S $1, R4
	BNE build

apply:
	MOVW work+24(FP), R0
	MOVW refs+16(FP), R2
	MOVW headers+20(FP), R3
	MOVW dst+4(FP), R12
	MOVW groups+32(FP), R14
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
group:
	MOVW.P 4(R3), R11
	WORD $0xe6af107b // SXTB R1,R11
	// Rotate bit 31 to bit 0. Subtracting 512 per reference preserves
	// all nine low bits, including the row-end flag, even on underflow.
	WORD $0xe1a0bfeb // ROR R11,R11,#31
	SUB.S $512, R11
	BCC done
ref:
	MOVHU.P 2(R2), R8
	SUB.S $512, R11
	ADD R8<<3, R0, R8
	MOVM.IA (R8), [R8,R9]
	// SMLABB on the low halves, SMLABT on the high halves.
	WORD $0xe1044881
	WORD $0xe1055981
	WORD $0xe10668c1
	WORD $0xe10779c1
	BCS ref
done:
	TST $1, R11
	WORD $0x18ac00f0 // STMNEIA R12!,{R4-R7}
	MOVW.NE $0, R4
	MOVW.NE $0, R5
	MOVW.NE $0, R6
	MOVW.NE $0, R7
	SUB.S $1, R14
	BNE group
	RET
