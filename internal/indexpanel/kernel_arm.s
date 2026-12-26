//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// The words below are LDR with a shifted index followed by SXTAB16
// with rotations 0 and 8. For each row pair, consume one byte per
// slot (or two bytes in the control) to keep all four sums in registers.
#define PAIR_ADD \
	WORD $0xe791c10c; WORD $0xe791b10b; \
	WORD $0xe684407c; WORD $0xe685547c; \
	WORD $0xe686607b; WORD $0xe687747b

TEXT ·pairRows(SB),NOSPLIT,$12-28
	MOVW dst+0(FP), R0
	MOVW codes+8(FP), R2
	MOVW blocks+16(FP), R12
	ADD R12<<9, R0, R12
	MOVW R12, end-4(SP)
tile:
	ADD $256, R0, R12
	MOVW R12, half-8(SP)
lane:
	MOVW R2, begin-12(SP)
	MOVW desc+12(FP), R3
	ADD $1, R3
	MOVW table+4(FP), R1
	MOVW count+20(FP), R8
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	MOVW wide+24(FP), R11
	CMP $0, R11
	BNE panel8
panel4:
	MOVBU.P 2(R3), R9
	CMP $0, R9
	BEQ advance4
slot4:
	MOVBU.P 16(R2), R11
	AND $15, R11, R12
	MOVW R11>>4, R11
	PAIR_ADD
	SUB.S $1, R9
	BNE slot4
advance4:
	ADD $64, R1
	SUB.S $1, R8
	BNE panel4
	B write
panel8:
	MOVBU.P 2(R3), R9
	CMP $0, R9
	BEQ advance8
slot8:
	MOVBU 16(R2), R11
	MOVBU.P 32(R2), R12
	PAIR_ADD
	SUB.S $1, R9
	BNE slot8
advance8:
	ADD $64, R1
	SUB.S $1, R8
	BNE panel8
write:
	MOVW R4->16, R8
	MOVW R5->16, R9
	WORD $0xe6bf4074 // SXTH R4, R4
	WORD $0xe6bf5075 // SXTH R5, R5
	MOVM.IA.W [R4,R5,R8,R9], (R0)
	ADD $240, R0, R11
	MOVW R6->16, R8
	MOVW R7->16, R9
	WORD $0xe6bf6076 // SXTH R6, R6
	WORD $0xe6bf7077 // SXTH R7, R7
	MOVM.IA [R6-R9], (R11)
	MOVW half-8(SP), R12
	CMP R12, R0
	BEQ next
	MOVW begin-12(SP), R2
	ADD $1, R2
	B lane
next:
	SUB $15, R2 // finish lane 15 and start the next group at lane 0
	ADD $256, R0
	MOVW end-4(SP), R12
	CMP R12, R0
	BNE tile
	RET

#define DIRECT \
	MOVBU.P 1(R2), R11; WORD $0xe791b10b; \
	WORD $0xe688807b; WORD $0xe689947b

TEXT ·indexRows(SB),NOSPLIT,$0-20
	MOVW dst+0(FP), R0
	MOVW b+4(FP), R1
	MOVW cols+8(FP), R2
	MOVW rows+12(FP), R3
	MOVW degree+16(FP), R4
row:
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R4, R5
	BLT tail
four:
	DIRECT
	DIRECT
	DIRECT
	DIRECT
	SUB.S $4, R5
	BGE four
tail:
	ADD.S $4, R5
	BEQ done
one:
	DIRECT
	SUB.S $1, R5
	BNE one
done:
	WORD $0xe6bf4078 // SXTH R4, R8
	WORD $0xe6bf5079 // SXTH R5, R9
	MOVW R8->16, R6
	MOVW R9->16, R7
	MOVM.IA.W [R4-R7], (R0)
	SUB.S $1, R3
	MOVW degree+16(FP), R4
	BNE row
	RET
