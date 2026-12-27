//go:build arm.6 && armprobe && jointprobe && !purego

#include "textflag.h"

// Expand each signed word to lanes (0,1),(2,3), matching jointBuildGo.
// SXTB16, SXTB16 ROR #8, PKHBT LSL #16, PKHTB ASR #16.
// Packed add/subtract is exact. Even a complete component of 128
// columns lies inside [-16384,16256] for each of the four lanes.
#define JOINTCOL \
	MOVBU.P 1(R2),R5; MOVW R5<<2(R1),R5; \
	WORD $0xe68f6075; WORD $0xe68f7475; \
	WORD $0xe6865817; WORD $0xe6877856; MOVW R5,R6
#define JOINTADD WORD $0xe6188f16; WORD $0xe6199f17
#define JOINTSUB WORD $0xe6188f76; WORD $0xe6199f77

TEXT ·jointBuildARM(SB),NOSPLIT,$8-20
	MOVW out+0(FP),R0
	MOVW b+4(FP),R1
	MOVW prog+8(FP),R2
	MOVW size+12(FP),R3
	ADD R2,R3
recipe:
	MOVBU.P 1(R2),R4
	ADD $1,R4
	MOVBU.P 1(R2),R11
	CMP $0,R11
	BEQ literal
	MOVW $0,R8
	MOVW $0,R9
	MOVW R11,R12
common:
	JOINTCOL
	JOINTADD
	SUB.S $1,R12
	BNE common
	MOVW R8,4(R13)
	MOVW R9,8(R13)
	MOVW h+16(FP),R5
	SUB R5,R11
entry:
	MOVW 4(R13),R8
	MOVW 8(R13),R9
	MOVW R11,R12
	CMP $0,R12
	BEQ save
missing:
	JOINTCOL
	JOINTSUB
	SUB.S $1,R12
	BNE missing
save:
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R4
	BNE entry
	B next
literal:
	MOVW h+16(FP),R11
direct:
	MOVW $0,R8
	MOVW $0,R9
	MOVW R11,R12
add:
	JOINTCOL
	JOINTADD
	SUB.S $1,R12
	BNE add
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R4
	BNE direct
next:
	CMP R2,R3
	BNE recipe
	RET

// LDRD reads two pairs of words. Widen the result with SXTH and ASR.
#define JOINTEND \
	JOINTADD; WORD $0xe6bf6078; MOVW R8->16,R7; \
	WORD $0xe6bf8079; MOVW R9->16,R9; \
	MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14

TEXT ·jointByteARM(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R1
	MOVW x+8(FP),R2
	MOVW y+12(FP),R3
	MOVW m+16(FP),R14
pair:
	MOVBU.P 1(R1),R5
	MOVBU.P 1(R1),R11
	MOVW R5<<3,R5
	WORD $0xe18280d5
	MOVW R11<<3,R5
	WORD $0xe18360d5
	JOINTEND
	BNE pair
	RET

TEXT ·jointRingARM(SB),NOSPLIT,$4-28
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R1
	MOVW x+8(FP),R2
	MOVW m+12(FP),R14
	MOVW width+16(FP),R4
	MOVW mask+24(FP),R3
	MOVW $0,R12
ring:
	MOVBU 0(R1),R11
	MOVBU 1(R1),R5
	MOVBU 2(R1),R6
	ORR R5<<8,R11
	ORR R6<<16,R11
	MOVW R11>>R12,R11
	ADD R4,R12
	ADD R12>>3,R1
	AND $7,R12
	AND R3,R11,R6
	MOVW R6<<3,R5
	WORD $0xe18280d5
	MOVW q+20(FP),R5
	MOVW R11>>R5,R11
	AND R3>>1,R11
	ADD R6,R11
	ADD $1,R11
	AND R3,R11
	MOVW R11<<3,R5
	WORD $0xe18260d5
	JOINTEND
	BNE ring
	RET
