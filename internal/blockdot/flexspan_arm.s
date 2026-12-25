//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// Pack two raw 4-byte rows into four signed halfword pairs. A successful
// column load always fits in this segment, even at an unaligned span.
#define PACK_DOT \
	WORD $0xe6879818; WORD $0xe688b857; \
	WORD $0xe68f7079; WORD $0xe68f8479; \
	WORD $0xe68f907b; WORD $0xe68fb47b; \
	WORD $0xe703371e; WORD $0xe704481e; WORD $0xe705591e; WORD $0xe7066b1e

// The single-item part uses the same two shifted SXTB16 and four
// halfword accumulations as the 4-byte CSR loop. R7 is the coefficient.
#define SINGLE \
	MOVHU.P 2(R1), R12; MOVB.P 1(R2), R7; WORD $0xe790c10c; \
	WORD $0xe68fe07c; WORD $0xe68fc47c; \
	WORD $0xe1033e87; WORD $0xe1044c87; WORD $0xe1055ec7; WORD $0xe1066cc7

TEXT ·flexRows4(SB),NOSPLIT,$44-36
	MOVW dst+4(FP), R8
	MOVW R8, out-4(SP)
	MOVW rows+20(FP), R9
	ADD R9<<4, R8, R9
	MOVW R9, end-8(SP)
	MOVW col+8(FP), R1
	MOVW val+12(FP), R2
	MOVW desc+16(FP), R8
	MOVW R8, head-12(SP)
	MOVW spans+28(FP), R8
	MOVW R8, nextSpan-16(SP)
	MOVW quads+32(FP), R8
	MOVW R8, nextQuad-20(SP)
row:
	MOVW $0, R3
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW b+0(FP), R0
	MOVW segments+24(FP), R8
	MOVW R8, parts-24(SP)
segment:
	MOVW head-12(SP), R11
	MOVW.P 4(R11), R7
	MOVW R11, head-12(SP)
	MOVW R7<<15, R8
	MOVW R8>>15, R8
	MOVW R7>>17, R9
	CMP $0, R9
	BEQ singles
	MOVW R0, base-28(SP)
	MOVW R1, cols-32(SP)
	MOVW R2, vals-36(SP)
	MOVW R8, extra-40(SP)
	MOVW nextQuad-20(SP), R1
span:
	MOVW R9, todo-44(SP)
	MOVW nextSpan-16(SP), R7
	MOVW.P 4(R7), R8
	MOVW R7, nextSpan-16(SP)
	MOVW R8>>16, R2
	MOVW R8<<16, R8
	MOVW base-28(SP), R0
	ADD R8>>14, R0, R0
quad:
	MOVW.P 4(R1), R12
	MOVW (R0), R7
	MOVW 8(R0), R8
	WORD $0xe68fe07c // SXTB16 R14,R12
	PACK_DOT
	MOVW 4(R0), R7
	MOVW 12(R0), R8
	WORD $0xe68fe47c // SXTB16 R14,R12,ROR #8
	PACK_DOT
	ADD $16, R0
	SUB.S $1, R2
	BNE quad
	MOVW todo-44(SP), R9
	SUB.S $1, R9
	BNE span
	MOVW R1, nextQuad-20(SP)
	MOVW base-28(SP), R0
	MOVW cols-32(SP), R1
	MOVW vals-36(SP), R2
	MOVW extra-40(SP), R8
singles:
	SUB.S $4, R8
	BLT rest
blocks:
	SINGLE
	SINGLE
	SINGLE
	SINGLE
	SUB.S $4, R8
	BGE blocks
rest:
	ADD.S $4, R8
	BEQ advance
one:
	SINGLE
	SUB.S $1, R8
	BNE one
advance:
	MOVW parts-24(SP), R8
	ADD $262144, R0
	SUB.S $1, R8
	MOVW R8, parts-24(SP)
	BNE segment
	MOVW out-4(SP), R8
	MOVM.IA.W [R3-R6], (R8)
	MOVW R8, out-4(SP)
	MOVW end-8(SP), R9
	CMP R8, R9
	BNE row
	RET
