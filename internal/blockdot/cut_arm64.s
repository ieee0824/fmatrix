//go:build chainbench && !purego

#include "textflag.h"

// The dictionary contains only the nonempty sets that occur.
// One sum: up to 256 original signed bytes in each 16-bit lane.
// One reference: widen four products into 32-bit accumulators.
TEXT ·cutMul4(SB),NOSPLIT,$0-72
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD size+16(FP), R2
	MOVD positions+24(FP), R3
	MOVD refs+32(FP), R4
	MOVD headers+40(FP), R5
	MOVD work+48(FP), R6
	MOVD d+56(FP), R7
	MOVD groups+64(FP), R8
	MOVD R6, R9
	CBZ R7, apply
build:
	MOVHU.P 2(R3), R12
	MOVHU.P 2(R2), R11
	FMOVS (R0)(R12<<2), F24
	SUBS $1, R11
	WORD $0x0f08a701 // SXTL V1.8H, V24.8B
	BEQ save
	SUBS $2, R11
	BLT tail
pair:
	MOVHU 2(R3), R13
	MOVHU.P 4(R3), R12
	FMOVS (R0)(R12<<2), F24
	FMOVS (R0)(R13<<2), F25
	SUBS $2, R11
	WORD $0x0e381021 // SADDW V1.8H, V1.8H, V24.8B
	WORD $0x0e391021 // SADDW V1.8H, V1.8H, V25.8B
	BGE pair
tail:
	TBZ $0, R11, save
	MOVHU.P 2(R3), R12
	FMOVS (R0)(R12<<2), F24
	WORD $0x0e381021
save:
	FMOVD.P F1, 8(R9)
	SUBS $1, R7
	BNE build

apply:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
group:
	MOVWU.P 4(R5), R9
	MOVB R9, R10
	VDUP R10, V5.H8
	UBFX $8, R9, $23, R11
	SUBS $4, R11
	BLT rest
four:
	MOVHU 2(R4), R13
	MOVHU 4(R4), R14
	MOVHU 6(R4), R15
	MOVHU.P 8(R4), R12
	FMOVD (R6)(R12<<3), F24
	FMOVD (R6)(R13<<3), F25
	FMOVD (R6)(R14<<3), F26
	FMOVD (R6)(R15<<3), F27
	SUBS $4, R11
	WORD $0x0e658300 // SMLAL V0.4S, V24.4H, V5.4H
	WORD $0x0e658321 // SMLAL V1.4S, V25.4H, V5.4H
	WORD $0x0e658340 // SMLAL V0.4S, V26.4H, V5.4H
	WORD $0x0e658361 // SMLAL V1.4S, V27.4H, V5.4H
	BGE four
rest:
	ADDS $4, R11
	BEQ done
one:
	MOVHU.P 2(R4), R12
	FMOVD (R6)(R12<<3), F24
	SUBS $1, R11
	WORD $0x0e658300
	BNE one
done:
	TBZ $31, R9, next
	VADD V1.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
next:
	SUBS $1, R8
	BNE group
	RET
