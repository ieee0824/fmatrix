//go:build !armprobe && !purego

#include "textflag.h"

// Selected 128-entry diagonals. The copied prefix lets each stream
// advance without a wrap check. The last band uses only even starts.
#define BAND \
	VLD1.P 16(R3), [V0.B16]; VLD1.P 16(R4), [V1.B16]; \
	WORD $0x0e200022; WORD $0x4e200023; \
	VST1.P [V2.H8,V3.H8], 32(R0)
TEXT ·bandFill(SB),NOSPLIT,$0-32
	MOVD out+0(FP), R0
	MOVD ext+8(FP), R1
	MOVD distances+16(FP), R7
	MOVD count+24(FP), R5
band:
	MOVBU.P 1(R7), R8
	ADD R8<<2, R1, R2
	CMP $57, R8
	BEQ last
	MOVD R1, R3
	MOVD R2, R4
	MOVD $8, R6
sixteen:
	BAND
	BAND
	BAND
	BAND
	SUBS $1, R6
	BNE sixteen
	SUBS $1, R5
	BNE band
	RET
last:
	MOVD $16, R6
even:
	VLD2.P 32(R1), [V0.S4,V1.S4]
	VLD2.P 32(R2), [V4.S4,V5.S4]
	WORD $0x0e200082 // SADDL V2.8H,V4.8B,V0.8B
	WORD $0x4e200083 // SADDL2 V3.8H,V4.16B,V0.16B
	VST1.P [V2.H8,V3.H8], 32(R0)
	SUBS $1, R6
	BNE even
	RET
