//go:build arm.6 && !purego && (!armprobe || maskprobe && tritprobe && code16probe && statesprobe)

#include "textflag.h"
#include "trit_mask_arm.h"

// R0=dst, R1=stream, R2=bank, R3=packed cursor in the last sweep.
// R4=header, R5=jump offset, R6:R7=table value, R8:R9=sum, R11=0x78.
// A jump extracts a nibble times eight, multiplies by five and shifts
// back one bit at ADD PC,PC,R5,LSR #1. Hence 20 bytes per skipped ID.
// ARM reads PC+8. The MOV R0,R0 after each jump is never executed.
#define SKIP_JUMP(bits) \
	AND bits,R11,R5; ADD R5<<2,R5,R5; WORD $0xe08ff0a5; WORD $0xe1a00000
#define SKIP_LOAD \
	MOVBU.P 1(R1),R12; SLL $3,R12,R12; WORD $0xe18260dc
#define SKIP_PLUS SKIP_LOAD; WORD $0xe6188f16; WORD $0xe6199f17
#define SKIP_MINUS SKIP_LOAD; SUB_PAIR
#define SKIP3(step) step; step; step
#define SKIP15(step) SKIP3(step); SKIP3(step); SKIP3(step); SKIP3(step); SKIP3(step)
#define SKIP_LOW \
	SKIP_JUMP(R4>>5); SKIP15(SKIP_PLUS); SKIP_JUMP(R4>>9); SKIP15(SKIP_MINUS)
#define SKIP_HIGH \
	SKIP_JUMP(R4>>13); SKIP15(SKIP_PLUS); SKIP_JUMP(R4>>17); SKIP15(SKIP_MINUS)
#define SKIP_ALIGN ADD $3,R1; BIC $3,R1

TEXT ·tritSkipScanARM(SB),NOSPLIT,$4-16
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD R3<<4,R0,R3
	MOVW R3,end-4(SP)
	MOVW $120,R11
row:
	MOVBU (R1),R3
	CMP $255,R3
	BEQ sparse
	FIRST7
	MORE8; MORE8; MORE8
	END_GROUP(3968)
emit:
	OUTPUT
	CMP R3,R0
	BNE row
	RET
sparse:
	// Even the empty list occupies one complete aligned word.
	MOVW (R1),R4
	ADD $3,R1
	MOVW $0,R8
	MOVW $0,R9
	SKIP_LOW
	ADD $2048,R2
	SKIP_HIGH
	SUB $2048,R2
	SKIP_ALIGN
	MOVW end-4(SP),R3
	B emit

TEXT ·tritSkipFirstARM(SB),NOSPLIT,$4-20
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD R3<<4,R0,R5
	MOVW R5,end-4(SP)
	ADD R3<<3,R0,R0
	MOVW $120,R11
row:
	MOVBU (R1),R3
	CMP $255,R3
	BEQ sparse
	FIRST7
	MORE8
	END_GROUP(1920)
emit:
	MOVM.IA.W [R8,R9],(R0)
	CMP R3,R0
	BNE row
	MOVW a+4(FP),R4
	SUB R4,R1,R4
	MOVW R4,used+16(FP)
	RET
sparse:
	MOVHU.P 2(R1),R4
	MOVW $0,R8
	MOVW $0,R9
	SKIP_LOW
	SKIP_ALIGN
	MOVW end-4(SP),R3
	B emit

TEXT ·tritSkipLastARM(SB),NOSPLIT,$4-16
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD R3<<4,R0,R5
	MOVW R5,end-4(SP)
	ADD R3<<3,R0,R3
	MOVW $120,R11
row:
	MOVBU (R1),R12
	CMP $255,R12
	BEQ sparse
	MOVW.P 16(R1),R12
	MOVM.IA.W (R3),[R8,R9]
	FIRST3
	ANOTHER4(-12)
	ANOTHER4(-8)
	ANOTHER4(-4)
	LOAD_PAIR(R12>>21,R12>>25)
	SUB $1920,R2
	MOVW end-4(SP),R12
	COMBINE
emit:
	OUTPUT
	CMP R12,R0
	BNE row
	RET
sparse:
	MOVHU.P 2(R1),R4
	MOVM.IA.W (R3),[R8,R9]
	SKIP_LOW
	SKIP_ALIGN
	MOVW end-4(SP),R12
	B emit
