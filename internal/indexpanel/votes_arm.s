//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && votesprobe && !purego

#include "textflag.h"

// events are 32-bit aligned. Each patch updates four signed int32
// results, extending the original int8 lanes before subtraction.
#define LOAD_EVENT \
	MOVW.P 4(R2),R4; MOVW R4>>8,R5; ADD R5<<4,R0,R5; \
	AND $127,R4,R4; MOVW R4<<2(R1),R11; MOVM.IA (R5),[R6-R9]
#define SAVE_EVENT \
	MOVM.IA [R6-R9],(R5); SUB.S $1,R3

TEXT ·voteFixARM(SB),NOSPLIT,$0-20
	MOVW dst+0(FP),R0
	MOVW b+4(FP),R1
	MOVW events+8(FP),R2
	MOVW add+12(FP),R3
	CMP $0,R3
	BEQ negatives
positives:
	LOAD_EVENT
	// SXTAB at byte rotations 0, 8, 16, 24.
	WORD $0xe6a6607b
	WORD $0xe6a7747b
	WORD $0xe6a8887b
	WORD $0xe6a99c7b
	SAVE_EVENT
	BNE positives
negatives:
	MOVW sub+16(FP),R3
	CMP $0,R3
	BEQ fixed
subtract:
	LOAD_EVENT
	WORD $0xe6afc07b
	SUB R12,R6
	WORD $0xe6afc47b
	SUB R12,R7
	WORD $0xe6afc87b
	SUB R12,R8
	WORD $0xe6afcc7b
	SUB R12,R9
	SAVE_EVENT
	BNE subtract
fixed:
	RET
