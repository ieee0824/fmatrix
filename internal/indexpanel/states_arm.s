//go:build arm.6 && armprobe && statesprobe && !purego

#include "textflag.h"

// A32 ARMv6 media operations. Store the same (0,1),(2,3) halfword
// order as Go, even when the streamed records have no word alignment.
// SXTB16 R6,R5 / SXTB16 R7,R5,ROR #8 give (0,2),(1,3).
// PKHBT R5,R6,R7,LSL #16 / PKHTB R7,R7,R6,ASR #16 restore lane order.
#define STATEDELTA \
	AND $127,R5; MOVW R5<<2(R1),R5; \
	WORD $0xe68f6075; WORD $0xe68f7475; \
	WORD $0xe6865817; WORD $0xe6877856; MOVW R5,R6
#define STATESUM WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·appendStateARM(SB),NOSPLIT,$4-24
	MOVW w+0(FP),R0
	MOVW b+4(FP),R1
	MOVW col+8(FP),R2
	MOVW prog+12(FP),R3
	MOVW count+16(FP),R4
	ADD R2,R4
	MOVW R2,R11
	MOVW $0,R8
	MOVW $0,R9
bias:
	MOVBU.P 1(R11),R5
	TST $128,R5
	BEQ skipbias
	STATEDELTA
	STATESUM
skipbias:
	CMP R4,R11
	BNE bias
	MOVM.IA [R8,R9],(R0)
	ADD $8,R0,R14
column:
	MOVBU.P 1(R2),R5
	MOVBU.P 1(R3),R11
	MOVBU.P 1(R3),R12
	TST $128,R5
	STATEDELTA
	// SSUB16NE R6,R5,R6 and SSUB16NE R7,R5,R7. Flags from TST.
	MOVW $0,R5
	WORD $0x16156f76
	WORD $0x16157f77
	CMP $0,R11
	BEQ extras
split:
	MOVBU.P 1(R3),R5
	ADD R5<<3,R0,R5
	MOVM.IA (R5),[R8,R9]
	STATESUM
	MOVM.IA.W [R8,R9],(R14)
	SUB.S $1,R11
	BNE split
extras:
	CMP $0,R12
	BEQ done
update:
	MOVBU.P 1(R3),R5
	ADD R5<<3,R0,R5
	MOVM.IA (R5),[R8,R9]
	STATESUM
	MOVM.IA [R8,R9],(R5)
	SUB.S $1,R12
	BNE update
done:
	CMP R2,R4
	BNE column
	MOVW prog+12(FP),R5
	SUB R5,R3,R3
	MOVW R3,ret+20(FP)
	RET

// LDRD R8,R9,[R2,R5], then LDRD R6,R7 with R3 and R4 bases.
// SXTH R6,R8 / SXTH R8,R9 select the low signed halfwords.
#define ENDSTATE \
	WORD $0xe6bf6078; MOVW R8->16,R7; \
	WORD $0xe6bf8079; MOVW R9->16,R9; \
	MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14

TEXT ·byteStateARM(SB),NOSPLIT,$4-24
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R1
	MOVW first+8(FP),R2
	MOVW second+12(FP),R3
	MOVW third+16(FP),R4
	MOVW m+20(FP),R14
byte:
	MOVBU 0(R1),R5
	MOVBU 1(R1),R11
	MOVBU 2(R1),R12
	MOVW R5<<3,R5
	WORD $0xe18280d5
	MOVW R11<<3,R5
	WORD $0xe18360d5
	ADD $3,R1
	STATESUM
	MOVW R12<<3,R5
	WORD $0xe18460d5
	STATESUM
	ENDSTATE
	BNE byte
	RET

TEXT ·bitStateARM(SB),NOSPLIT,$4-48
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R1
	MOVW first+8(FP),R2
	MOVW second+12(FP),R3
	MOVW third+16(FP),R4
	MOVW m+20(FP),R14
	MOVW $0,R12
bits:
	// Caller's count guarantees all four bytes are within the payload.
	MOVBU 0(R1),R11
	MOVBU 1(R1),R5
	MOVBU 2(R1),R6
	MOVBU 3(R1),R7
	ORR R5<<8,R11
	ORR R6<<16,R11
	ORR R7<<24,R11
	MOVW R11>>R12,R11
	MOVW width+44(FP),R5
	ADD R5,R12
	ADD R12>>3,R1
	AND $7,R12
	MOVW xMask+24(FP),R5
	AND R11,R5
	MOVW R5<<3,R5
	WORD $0xe18280d5
	MOVW x+36(FP),R5
	MOVW R11>>R5,R11
	MOVW yMask+28(FP),R5
	AND R11,R5
	MOVW R5<<3,R5
	WORD $0xe18360d5
	MOVW y+40(FP),R5
	MOVW R11>>R5,R11
	STATESUM
	MOVW zMask+32(FP),R5
	AND R11,R5
	MOVW R5<<3,R5
	WORD $0xe18460d5
	STATESUM
	ENDSTATE
	BNE bits
	RET
