//go:build chainbench && !purego

#include "textflag.h"

// R2 and R3 move forward monotonically, independent of the destination.
// V0 is the only live row. R12 is the first wide opcode.
#define LOAD4 \
	MOVHU.P 2(R2), R11; ADD R11<<4, R1, R11; VLD1 (R11), [V1.S4]

TEXT ·restoreOrdered4(SB),NOSPLIT,$0-40
	MOVD dst+0(FP), R0
	MOVD partial+8(FP), R1
	MOVD code+16(FP), R2
	MOVD desc+24(FP), R3
	MOVD n+32(FP), R4
	MOVD $65534, R12
row:
	MOVWU.P 4(R3), R5
	LSR $16, R5, R6
	ADD R6<<4, R0, R6
	AND $65535, R5, R10
	TBZ $15, R10, seed
	CMP R12, R10
	BHS wide
	UBFX $8, R10, $7, R9
	AND $255, R10, R10
counts:
	CBZ R9, positive
subtract:
	LOAD4
	VSUB V1.S4, V0.S4, V0.S4
	SUBS $1, R9
	BNE subtract
positive:
	CBZ R10, store
add:
	LOAD4
	VADD V1.S4, V0.S4, V0.S4
	SUBS $1, R10
	BNE add
store:
	VST1 [V0.S4], (R6)
	SUBS $1, R4
	BNE row
	RET
wide:
	BEQ wideseed
	MOVHU.P 2(R2), R9
	MOVHU.P 2(R2), R10
	B counts
wideseed:
	MOVHU.P 2(R2), R10
seed:
	CBZ R10, zero
	MOVHU.P 2(R2), R11
	ADD R11<<4, R1, R11
	VLD1 (R11), [V0.S4]
	SUBS $1, R10
	BNE add
	B store
zero:
	VEOR V0.B16, V0.B16, V0.B16
	B store
