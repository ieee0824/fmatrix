//go:build arm.6 && armprobe && code16probe && !purego

#include "textflag.h"

// ARM1176, little-endian. SXTB16 twice, then PKHBT/PKHTB.
#define NEXTCOL \
	MOVW.P 4(R1),R5; WORD $0xe68f6075; WORD $0xe68f7475; \
	WORD $0xe6865817; WORD $0xe6877856; MOVW R5,R6

TEXT ·codeExpandARM(SB),NOSPLIT,$0-8
	MOVW out+0(FP),R0
	MOVW b+4(FP),R1
	MOVW $128,R2
expand:
	NEXTCOL
	MOVM.IA.W [R6,R7],(R0)
	SUB.S $1,R2
	BNE expand
	RET

// a in R3:R4, b in R8:R9 and c in R6:R7.
#define BC WORD $0xe618bf16; WORD $0xe619cf17; MOVM.IA.W [R11,R12],(R0)
#define AC WORD $0xe613bf16; WORD $0xe614cf17; MOVM.IA.W [R11,R12],(R0)
#define AB WORD $0xe613bf18; WORD $0xe614cf19; MOVM.IA.W [R11,R12],(R0)

TEXT ·codeTripleARM(SB),NOSPLIT,$0-16
	MOVW out+0(FP),R0
	MOVW b+4(FP),R1
	MOVW n+8(FP),R2
triple:
	NEXTCOL
	MOVW R6,R3
	MOVW R7,R4
	NEXTCOL
	MOVW R6,R8
	MOVW R7,R9
	NEXTCOL
	MOVM.IA.W [R3,R4],(R0)
	MOVW narrow+12(FP),R5
	CMP $0,R5
	BNE near
	MOVM.IA.W [R8,R9],(R0)
	MOVM.IA.W [R6,R7],(R0)
	BC
	AC
	AB
	B again
near:
	AB
	AC
	MOVM.IA.W [R6,R7],(R0)
	MOVM.IA.W [R8,R9],(R0)
	BC
again:
	SUB.S $1,R2
	BNE triple
	RET

#define ADDLANES WORD $0xe6188f16; WORD $0xe6199f17
#define WRITE4 \
	WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; \
	MOVW R9->16,R9; MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14
#define CREAD MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define FIRST CREAD; WORD $0xe18280d5
#define MORE CREAD; WORD $0xe18260d5; ADDLANES

TEXT ·codeWideARM(SB),NOSPLIT,$4-20
	MOVW out+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R2
	MOVW m+12(FP),R14
	MOVW d+16(FP),R3
	CMP $2,R3
	BEQ two
	BLO one
	CMP $4,R3
	BEQ four
	BLO three
five:
	FIRST
	MORE
	MORE
	MORE
	MORE
	WRITE4
	BNE five
	RET
four:
	FIRST
	MORE
	MORE
	MORE
	WRITE4
	BNE four
	RET
three:
	FIRST
	MORE
	MORE
	WRITE4
	BNE three
	RET
two:
	FIRST
	MORE
	WRITE4
	BNE two
	RET
one:
	FIRST
	WRITE4
	BNE one
	RET

#define READPAIR MOVBU.P 1(R1),R5; MOVBU.P 1(R1),R11
#define GETPAIR \
	MOVW R5<<3,R5; WORD $0xe18280d5; MOVW R11<<3,R5; WORD $0xe18260d5; ADDLANES
// SADD16HI adds Z to both halfword pairs iff the indices descend.
#define ORDERADD CMP R11,R5; GETPAIR; WORD $0x86188f13; WORD $0x86199f14

TEXT ·codePairARM(SB),NOSPLIT,$4-24
	MOVW out+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R2
	MOVW m+12(FP),R14
	MOVW kind+16(FP),R12
	MOVW 2056(R2),R3
	MOVW 2060(R2),R4
	CMP $1,R12
	BEQ nearloop
	BLO general
ordered:
	READPAIR
	ORDERADD
	WRITE4
	BNE ordered
	B done
nearloop:
	READPAIR
	SUB R11,R5,R6
	ADD $4,R6
	CMP $8,R6
	BLS close
	ORDERADD
	WRITE4
	BNE nearloop
	B done
general:
	READPAIR
close:
	AND R5,R11,R6
	CMP $240,R6
	BHS done
	MOVW $171,R6
	MUL R5,R6,R6
	MOVW R6>>10,R6
	SUB R6<<1,R11,R7
	SUB R6<<2,R7
	CMP $6,R7
	BLO match
	ORDERADD
	B store
match:
	ADD $247,R7,R11
	CMP $1,R12
	ADD.EQ $3,R11
	GETPAIR
	MOVW 2064(R2),R6
	MOVW 2068(R2),R7
	ADDLANES
store:
	WRITE4
	BEQ done
	CMP $1,R12
	BEQ nearloop
	B general
done:
	MOVW R14,ret+20(FP)
	RET

TEXT ·codeFlagARM(SB),NOSPLIT,$4-20
	MOVW out+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R2
	MOVW m+12(FP),R14
	MOVW extra+16(FP),R3
	ADD $2048,R2,R4
flags:
	READPAIR
	GETPAIR
	MOVBU.P 1(R3),R5
	MOVW R5<<3,R5
	WORD $0xe18460d5
	ADDLANES
	WRITE4
	BNE flags
	RET
