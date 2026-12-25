//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// R4-R7 hold the running sum. In the common delta loop the upper byte
// of R14 is the drop count and the lower byte is the add count.
#define LOAD4 \
	MOVHU.P 2(R2), R8; ADD R8<<4, R1, R8; MOVM.IA (R8), [R8,R9,R11,R12]
#define DROP4 \
	LOAD4; SUB R8, R4; SUB R9, R5; SUB R11, R6; SUB R12, R7

TEXT ·restoreOrdered4(SB),NOSPLIT,$8-20
	MOVW dst+0(FP), R0
	MOVW partial+4(FP), R1
	MOVW code+8(FP), R2
	MOVW desc+12(FP), R3
	MOVW n+16(FP), R8
	ADD R8<<2, R3, R8
	MOVW R8, stop-4(SP)
row:
	MOVHU (R3), R14
	CMP $32768, R14
	BLO seed
	CMP $65534, R14
	BHS wide
	SUB $32768, R14
	CMP $256, R14
	BLO positive
subtract:
	DROP4
	SUB $256, R14
	CMP $256, R14
	BHS subtract
positive:
	CMP $0, R14
	BEQ store
add:
	LOAD4
	ADD R8, R4
	ADD R9, R5
	ADD R11, R6
	ADD R12, R7
	SUB.S $1, R14
	BNE add
store:
	MOVHU 2(R3), R8
	ADD $4, R3
	ADD R8<<4, R0, R8
	MOVM.IA [R4-R7], (R8)
	MOVW stop-4(SP), R8
	CMP R8, R3
	BNE row
	RET
wide:
	BEQ wideseed
	MOVHU.P 2(R2), R14
	MOVHU.P 2(R2), R8
	MOVW R8, remain-8(SP)
	CMP $0, R14
	BEQ wideplus
wideminus:
	DROP4
	SUB.S $1, R14
	BNE wideminus
wideplus:
	MOVW remain-8(SP), R14
	B positive
wideseed:
	MOVHU.P 2(R2), R14
seed:
	CMP $0, R14
	BEQ zero
	MOVHU.P 2(R2), R8
	ADD R8<<4, R1, R8
	MOVM.IA (R8), [R4-R7]
	SUB.S $1, R14
	BNE add
	B store
zero:
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	B store
