//go:build !purego && arm.6 && armprobe && cutsprobe && pitchprobe

#include "textflag.h"

// cutLUTARM's eight-bit scan with a register increment for every layout.
// LDRD R6,R7,[R2,R5] then SADD16 of each halfword pair. Every lane
// stays in [-16384,16256], even if every column is selected.
#define PITCH_BYTE \
	MOVBU.P 1(R1),R5; MOVW R5<<3,R5; \
	WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17; ADD R3,R2
#define PITCH_FOUR PITCH_BYTE; PITCH_BYTE; PITCH_BYTE; PITCH_BYTE

TEXT ·pitchRowsARM(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R12
	MOVW m+12(FP),R14
	MOVW pitchB+16(FP),R3
pitchLoop:
	MOVW R12,R2
	MOVW $0,R8
	MOVW $0,R9
	PITCH_FOUR
	PITCH_FOUR
	PITCH_FOUR
	PITCH_FOUR
	WORD $0xe6bf6078 // SXTH R6,R8
	MOVW R8->16,R7
	WORD $0xe6bf8079 // SXTH R8,R9
	MOVW R9->16,R9
	MOVM.IA.W [R6-R9],(R0)
	SUB.S $1,R14
	BNE pitchLoop
	RET
