// R8 and R9 hold the signed halfword pairs (0,2) and (1,3).
// The coefficient in R1 is signed. SMLABB scales the low halves
// and SMLABT the high halves, in output order.
#define SHARE_SCALE \
	WORD $0xe1044881; WORD $0xe1055981; WORD $0xe10668c1; WORD $0xe10779c1

// LDR R1,[R0,R1,LSL #2], then SXTAB16 with rotations 0 and 8.
#define SHARE_DIRECT \
	MOVHU.P 2(R2), R1; WORD $0xe7901101; \
	WORD $0xe6888071; WORD $0xe6899471

#ifdef SINGLE_INDEX
#define PLAN_D d+28(FP)
#define PLAN_GROUPS groups+32(FP)
#define PLAN_HEADERS headers+20(FP)
#define PLAN_WORK work+24(FP)
#else
#define PLAN_D d+32(FP)
#define PLAN_GROUPS groups+36(FP)
#define PLAN_HEADERS headers+24(FP)
#define PLAN_WORK work+28(FP)
#endif
	MOVW PLAN_D, R4
	CMP $0, R4
	BEQ apply
	MOVW b+0(FP), R0
	MOVW size+8(FP), R1
	MOVW positions+12(FP), R2
	MOVW PLAN_WORK, R3
build:
	// Every shared set has at least two positions. Start two independent
	// gathers before consuming the first word. No speculative tail loads.
	MOVHU.P 2(R2), R6
	MOVHU.P 2(R2), R7
	MOVHU.P 2(R1), R5
	WORD $0xe7906106 // LDR R6,[R0,R6,LSL #2]
	WORD $0xe7907107 // LDR R7,[R0,R7,LSL #2]
	SUB.S $2, R5
	WORD $0xe68f8076 // SXTB16 R8,R6
	WORD $0xe68f9476 // SXTB16 R9,R6,ROR #8
	WORD $0xe6888077 // SXTAB16 R8,R8,R7
	WORD $0xe6899477 // SXTAB16 R9,R9,R7,ROR #8
	BEQ save
	SUB.S $2, R5
	BLT odd
pair:
	MOVHU.P 2(R2), R6
	MOVHU.P 2(R2), R7
	WORD $0xe7906106
	WORD $0xe7907107
	SUB.S $2, R5
	WORD $0xe6888076
	WORD $0xe6899476
	WORD $0xe6888077
	WORD $0xe6899477
	BGE pair
	TST $1, R5
	BEQ save
odd:
	MOVHU.P 2(R2), R6
	WORD $0xe7906106
	WORD $0xe6888076
	WORD $0xe6899476
save:
	MOVM.IA.W [R8,R9], (R3)
	SUB.S $1, R4
	BNE build

apply:
#ifdef SINGLE_INDEX
	MOVW indices+16(FP), R2
#else
	MOVW refs+16(FP), R14
	MOVW R14, nextRef-4(SP)
	MOVW direct+20(FP), R2
#endif
	MOVW PLAN_HEADERS, R3
#ifdef PACKED_COUNT
	MOVW PLAN_GROUPS, R14
	ADD R14<<2, R3, R14
#else
	MOVW PLAN_GROUPS, R9
	ADD R9<<2, R3, R9
	MOVW R9, end-8(SP)
#endif
	MOVW dst+4(FP), R12
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
group:
	MOVW.P 4(R3), R11
	// ROR #31 puts the reference count at the top and row-end at bit 0.
	// Each subtraction preserves the low 21 bits even on underflow.
	WORD $0xe1a0bfeb // ROR R11,R11,#31
	SUB.S $2097152, R11
	BCC direct
	MOVW PLAN_WORK, R0
#ifndef SINGLE_INDEX
	MOVW nextRef-4(SP), R14
#endif
	MOVB -4(R3), R1
ref:
#ifdef SINGLE_INDEX
	MOVHU.P 2(R2), R8
#else
	MOVHU.P 2(R14), R8
#endif
	SUB.S $2097152, R11
	ADD R8<<3, R0, R8
	MOVM.IA (R8), [R8,R9]
	SHARE_SCALE
	BCS ref
#ifndef SINGLE_INDEX
	MOVW R14, nextRef-4(SP)
#endif
direct:
	// Drop the exhausted reference count. Bits 31..20 now count direct
	// positions, bit 11 records row-end. Process at most 256 at a time.
	MOVW R11<<11, R11
#ifdef PACKED_COUNT
	// Keep end in R14 for headers of 0..255 direct positions.
	// Bits 19..0 of R11 survive subtraction even across underflow.
	CMP $1048576, R11
	BCC done
	MOVW b+0(FP), R0
	TST $0xf0000000, R11
	BNE long
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4194304, R11
	BCC smallTail
smallFour:
	SHARE_DIRECT
	SHARE_DIRECT
	SHARE_DIRECT
	SHARE_DIRECT
	SUB.S $4194304, R11
	BCS smallFour
smallTail:
	// We overshot by four. Pre-decrement by one for the scalar tail.
	ADD.S $3145728, R11
	BCC smallScale
smallOne:
	SHARE_DIRECT
	SUB.S $1048576, R11
	BCS smallOne
smallScale:
	MOVB -4(R3), R1
	SHARE_SCALE
	B done
long:
	MOVW R14, savedEnd-4(SP)
	MOVW R11>>20, R14
#else
	MOVW.S R11>>20, R14
	BEQ done
	MOVW b+0(FP), R0
#endif
chunk:
	CMP $256, R14
	MOVW.HI $256, R14
	SUB R14<<20, R11
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R14
	BLT tail
four:
	SHARE_DIRECT
	SHARE_DIRECT
	SHARE_DIRECT
	SHARE_DIRECT
	SUB.S $4, R14
	BGE four
tail:
	ADD.S $4, R14
	BEQ scale
one:
	SHARE_DIRECT
	SUB.S $1, R14
	BNE one
scale:
	MOVB -4(R3), R1
	SHARE_SCALE
	MOVW.S R11>>20, R14
	BNE chunk
#ifdef PACKED_COUNT
	MOVW savedEnd-4(SP), R14
done:
#else
done:
	MOVW end-8(SP), R9
#endif
	TST $2048, R11
	WORD $0x18ac00f0 // STMNEIA R12!,{R4-R7}
	MOVW.NE $0, R4
	MOVW.NE $0, R5
	MOVW.NE $0, R6
	MOVW.NE $0, R7
#ifdef PACKED_COUNT
	CMP R3, R14
#else
	CMP R3, R9
#endif
	BNE group
	RET
