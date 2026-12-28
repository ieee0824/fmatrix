//go:build arm.6 && !purego && (!armprobe || bookprobe && tritprobe && code16probe && statesprobe)

#include "textflag.h"

// For a checked trit v in byte k, shifting right by 8*k+1 exports v&1
// to C (present). The AND retains only bit 4 of v, now bit 3 (negative).
// STRHCS R12,[R0],#2 writes and increments only when C is set.
#define LANE(reg,shift,j) \
	AND.S reg>>shift,R5,R12; ORR.CS $(16*(j)),R12; WORD $0x20c0c0b2

#define FOUR(reg,j) \
	LANE(reg,1,j); LANE(reg,9,(j)+1); LANE(reg,17,(j)+2); LANE(reg,25,(j)+3)

#define BLOCK(j) \
	MOVM.IA.W (R1),[R6-R9]; FOUR(R6,j); FOUR(R7,(j)+4); \
	FOUR(R8,(j)+8); FOUR(R9,(j)+12)

// Only on the short path, compare the limit against the cursor for a
// present trit. At equality, skip STRHHI R12,[R0] and advance the cursor
// once past the limit. Further stores are suppressed until failure.
#define BOUNDED(shift) \
	AND.S R6>>shift,R5,R12; CMP.CS R0,R2; ORR.HI R8,R12; \
	WORD $0x81c0c0b0; ADD.CS $2,R0; ADD $16,R8

TEXT ·tritDirectDualARM(SB),NOSPLIT,$0-20
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD R0,R2,R4
	SUB R3,R4,R2
	MOVW $8,R5
next:
	MOVW R0,R11
	SUB R0,R2,R12
	CMP $256,R12
	BLO short
	BLOCK(0)
	BLOCK(16)
	BLOCK(32)
	BLOCK(48)
	BLOCK(64)
	BLOCK(80)
	BLOCK(96)
	BLOCK(112)
finish:
	SUB R11,R0,R12
	MOVW $128,R6
	SUB R12>>1,R6,R6
	MOVB.W R6,-1(R4)
	SUB.S $1,R3
	BNE next
	CMP R2,R0
	MOVW $0,R5
	MOVW.EQ $1,R5
	MOVW R5,ok+16(FP)
	RET

short:
	MOVW $0,R8
piece:
	MOVW.P 4(R1),R6
	CMP $0,R6
	ADD.EQ $64,R8
	BEQ advance
	BOUNDED(1)
	BOUNDED(9)
	BOUNDED(17)
	BOUNDED(25)
advance:
	CMP $2048,R8
	BLO piece
	CMP R0,R2
	BHS finish
	MOVW $0,R5
	MOVW R5,ok+16(FP)
	RET
