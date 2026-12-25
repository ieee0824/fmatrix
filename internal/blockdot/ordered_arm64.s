//go:build chainbench && !purego

#include "textflag.h"

// R2 and R3 move forward monotonically, independent of the destination.
// V0 is the only live row. R12 is the first wide opcode.
// LDR Q1, [X1, X11, LSL #4]. Go asm lacks this indexed FMOVQ form.
#define LOAD4 \
	MOVHU.P 2(R2), R11; WORD $0x3ceb7821

TEXT ·restoreOrdered4(SB),NOSPLIT,$0-40
	MOVD dst+0(FP), R0
	MOVD partial+8(FP), R1
	MOVD code+16(FP), R2
	MOVD desc+24(FP), R3
	MOVD n+32(FP), R4
	MOVD $65534, R12
row:
	MOVWU.P 4(R3), R5
	AND $65535, R5, R6
	LSR $16, R5, R10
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
	WORD $0x3ca67800 // STR Q0, [X0, X6, LSL #4]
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
	WORD $0x3ceb7820 // LDR Q0, [X1, X11, LSL #4]
	SUBS $1, R10
	BNE add
	B store
zero:
	VEOR V0.B16, V0.B16, V0.B16
	B store
