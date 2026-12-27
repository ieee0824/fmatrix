//go:build !purego && arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe

#include "textflag.h"
#include "pitch_scan.h"

TEXT ·stripEightARM(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R12
	MOVW m+12(FP),R14
	MOVW pitchB+16(FP),R3
eightLoop:
	MOVW R12,R2
	MOVW $0,R8
	MOVW $0,R9
	PITCH_FOUR
	PITCH_FOUR
	WORD $0xe6bf6078
	MOVW R8->16,R7
	WORD $0xe6bf8079
	MOVW R9->16,R9
	MOVM.IA.W [R6-R9],(R0)
	SUB.S $1,R14
	BNE eightLoop
	RET
