//go:build arm.6 && armprobe && holesprobe && !purego

#include "textflag.h"

// Natural pair order (0,1),(2,3) in these tables. The recipe
// deltas on the Go stack need not be doubleword aligned.
#define ADD16 WORD $0xe6188f16; WORD $0xe6199f17
#define DELTA(off) \
	MOVW R4>>off,R5; AND $31,R5; ADD R5<<3,R2,R5; \
	MOVM.IA (R5),[R6,R7]; ADD16

TEXT ·omitTable(SB),NOSPLIT,$0-24
	MOVW dst+0(FP),R0
	MOVW keys+4(FP),R1
	MOVW delta+8(FP),R2
	MOVW n+12(FP),R3
	MOVW seed_lo+16(FP),R11
	MOVW seed_hi+20(FP),R12
next:
	MOVHU.P 2(R1),R4
	MOVW R11,R8
	MOVW R12,R9
	DELTA(10)
	DELTA(5)
	AND $31,R4,R5
	ADD R5<<3,R2,R5
	MOVM.IA (R5),[R6,R7]
	ADD16
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R3
	BNE next
	RET

#define FINISH \
	WORD $0xe6bf4078; MOVW R8->16,R5; WORD $0xe6bf6079; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14
// SHADD16 r8,r8,r6 and SHADD16 r9,r9,r7.
#define AVG \
	WORD $0xe18360d5; WORD $0xe6388f16; WORD $0xe6399f17; FINISH

TEXT ·halfOmissions(SB),NOSPLIT,$4-24
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R2
	MOVW w+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW second+16(FP),R12
	MOVW stride+20(FP),R4
	MOVW R12<<3,R12
	CMP $2,R4
	BNE wide
narrow:
	MOVBU.P 1(R2),R5
	MOVW R5<<3,R5
	WORD $0xe18380d5
	MOVBU.P 1(R2),R5
	ADD R5<<3,R12,R5
	AVG
	BNE narrow
	RET
wide:
	MOVBU.P 1(R2),R5
	MOVBU.P 1(R2),R4
	AND $15,R4,R6
	ORR R6<<8,R5
	MOVW R5<<3,R5
	WORD $0xe18380d5
	MOVBU.P 1(R2),R5
	MOVW R4>>4,R4
	ORR R5<<4,R4,R5
	MOVW R5<<3,R5
	AVG
	BNE wide
	RET

#define OMIT \
	MOVBU.P 1(R2),R5; MOVW R5<<3,R5; WORD $0xe18360d5; ADD16
#define FOUR_OMIT MOVW R11,R8; MOVW R12,R9; OMIT; OMIT; OMIT; OMIT

TEXT ·omittedRows(SB),NOSPLIT,$4-28
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R2
	MOVW w+8(FP),R3
	MOVW rows+12(FP),R14
	MOVW count+16(FP),R4
	MOVW seed_lo+20(FP),R11
	MOVW seed_hi+24(FP),R12
	CMP $4,R4
	BEQ four
	CMP $5,R4
	BEQ five
six:
	FOUR_OMIT
	OMIT
	OMIT
	FINISH
	BNE six
	RET
five:
	FOUR_OMIT
	OMIT
	FINISH
	BNE five
	RET
four:
	FOUR_OMIT
	FINISH
	BNE four
	RET
