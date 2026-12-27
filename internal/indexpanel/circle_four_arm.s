//go:build arm.6 && armprobe && fourprobe && !purego

#include "textflag.h"

// A32 probe uses the 336-word table. The low bytes alternate
// between R11 and R12's two quartet profiles.
#define INDEX(hi) \
	AND $255,R4,R5; AND $255,hi,R6; ORR R6<<8,R5; MOVW R5<<3,R5
#define NEXT(hi) \
	MOVW R4>>8,R4; MOVW hi>>8,hi
#define PAIR(hi) \
	INDEX(hi); WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·circleFourRows(SB),NOSPLIT,$4-32
	MOVW dst+0(FP),R0
	MOVW low+4(FP),R1
	MOVW tags+8(FP),R2
	MOVW table+20(FP),R3
	MOVW rows+24(FP),R14
loop:
	MOVHU.P 2(R2),R5
	MOVW high+12(FP),R6
	AND $255,R5,R4
	MOVW R5>>8,R5
	BIC R5,R4,R7
	AND $128,R7
	ADD R7,R4
	WORD $0xe796b104 // LDR R11,[R6,R4,LSL #2]
	WORD $0xe796c105 // LDR R12,[R6,R5,LSL #2]
	MOVW.P 4(R1),R4
	INDEX(R11)
	WORD $0xe18380d5
	NEXT(R11)
	PAIR(R12)
	NEXT(R12)
	PAIR(R11)
	NEXT(R11)
	PAIR(R12)
	MOVW R12>>8,R12
	MOVW.P 4(R1),R4
	PAIR(R11)
	NEXT(R11)
	PAIR(R12)
	NEXT(R12)
	PAIR(R11)
	NEXT(R11)
	PAIR(R12)
	WORD $0xe6bf4078
	WORD $0xe6bf5079
	MOVW R8->16,R6
	MOVW R9->16,R7
	MOVM.IA.W [R4-R7],(R0)
	SUB.S $1,R14
	BNE loop
	RET
