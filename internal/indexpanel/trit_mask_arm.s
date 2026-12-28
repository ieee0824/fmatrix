//go:build arm.6 && !purego && (!armprobe || maskprobe)

#include "textflag.h"

// Four rows A,B,C,D of the right matrix, one word each. R2-R9 hold four
// subset sums in (0,2),(1,3) order. C remains packed in R11 throughout.
// SXTAB16 adds the even bytes, or the odd bytes with ROR #8.
#define ADD_C \
	WORD $0xe682207b; WORD $0xe683347b; WORD $0xe684407b; WORD $0xe685547b; \
	WORD $0xe686607b; WORD $0xe687747b; WORD $0xe688807b; WORD $0xe689947b

// R12,R14 contain D-C after the two SSUB16s. C+D is formed from D by
// applying ADD_C again. No reads from the table are needed.
#define REPLACE_C \
	WORD $0xe68fe47c; WORD $0xe68fc07c; \
	WORD $0xe61eef73; WORD $0xe61ccf72; \
	WORD $0xe6122f1c; WORD $0xe6133f1e; WORD $0xe6144f1c; WORD $0xe6155f1e; \
	WORD $0xe6166f1c; WORD $0xe6177f1e; WORD $0xe6188f1c; WORD $0xe6199f1e

#define TABLE \
	MOVM.IA.W (R1),[R4,R6,R11,R12]; MOVW $0,R2; MOVW $0,R3; \
	WORD $0xe68f5474; WORD $0xe68f7476; WORD $0xe68f4074; WORD $0xe68f6076; \
	WORD $0xe6148f16; WORD $0xe6159f17; MOVM.IA.W [R2-R9],(R0); \
	ADD_C; MOVM.IA.W [R2-R9],(R0); \
	REPLACE_C; MOVM.IA.W [R2-R9],(R0); \
	ADD_C; MOVM.IA.W [R2-R9],(R0)

TEXT ·tritMaskBuildARM(SB),NOSPLIT,$4-8
	MOVW $w+0(FP),R2
	MOVM.IA (R2),[R0,R1]
	ADD $512,R1,R3
	MOVW R3,end-4(SP)
build:
	TABLE; TABLE; TABLE; TABLE
	MOVW end-4(SP),R3
	CMP R3,R1
	BNE build
	RET

// One half-table for readers that schedule the two passes separately.
TEXT ·tritMaskBuildHalfARM(SB),NOSPLIT,$4-8
	MOVW $w+0(FP),R2
	MOVM.IA (R2),[R0,R1]
	ADD $256,R1,R3
	MOVW R3,end-4(SP)
buildHalf:
	TABLE; TABLE; TABLE; TABLE
	MOVW end-4(SP),R3
	CMP R3,R1
	BNE buildHalf
	RET

#include "trit_mask_arm.h"

TEXT ·tritMaskScanARM(SB),NOSPLIT,$4-16
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R3]
	ADD R3<<4,R0,R3
	MOVW R3,end-4(SP)
	MOVW $120,R11
scan:
	FIRST7
	MORE8; MORE8; MORE8
	END_GROUP(3968)
	OUTPUT
	CMP R3,R0
	BNE scan
	RET

TEXT ·tritMaskHalfARM(SB),NOSPLIT,$4-20
	MOVW b+8(FP),R1
half:
	MOVW w+12(FP),R0
	ADD $256,R1,R3
	MOVW R3,end-4(SP)
build16:
	TABLE; TABLE; TABLE; TABLE
	MOVW end-4(SP),R3
	CMP R3,R1
	BNE build16
	MOVW b+8(FP),R4
	SUB R4,R1,R4
	SUB $2048,R0,R2
	MOVW dst+0(FP),R0
	MOVW a+4(FP),R1
	MOVW m+16(FP),R3
	ADD R3<<4,R0,R5
	MOVW R5,end-4(SP)
	MOVW $120,R11
	CMP $256,R4
	BNE second
	ADD R3<<3,R0,R0
firstrow:
	FIRST7
	MORE8
	END_GROUP(1920)
	ADD $16,R1
	MOVM.IA.W [R8,R9],(R0)
	CMP R3,R0
	BNE firstrow
	MOVW b+8(FP),R1
	ADD $256,R1
	B half
second:
	ADD R3<<3,R0,R3
	ADD $16,R1
lastrow:
	MOVW.P 32(R1),R12
	MOVM.IA.W (R3),[R8,R9]
	FIRST3
	ANOTHER4(-28)
	ANOTHER4(-24)
	ANOTHER4(-20)
	LOAD_PAIR(R12>>21,R12>>25)
	SUB $1920,R2
	MOVW end-4(SP),R12
	COMBINE
	OUTPUT
	CMP R12,R0
	BNE lastrow
	RET
