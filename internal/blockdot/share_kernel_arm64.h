	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD size+16(FP), R2
	MOVD positions+24(FP), R3
#ifdef SINGLE_INDEX
	MOVD indices+32(FP), R4
	MOVD headers+40(FP), R5
	MOVD work+48(FP), R6
	MOVD d+56(FP), R7
	MOVD groups+64(FP), R8
#define POS R4
#else
	MOVD refs+32(FP), R4
	MOVD direct+40(FP), R19
	MOVD headers+48(FP), R5
	MOVD work+56(FP), R6
	MOVD d+64(FP), R7
	MOVD groups+72(FP), R8
#define POS R19
#endif
#include "cut_table_arm64.h"
apply:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
group:
	MOVWU.P 4(R5), R9
	MOVB R9, R10
	VDUP R10, V5.H8
	UBFX $20, R9, $11, R11
	CBZ R11, done
#include "cut_refs_arm64.h"
done:
	UBFX $8, R9, $12, R10
	CBZ R10, write
chunk:
	MOVD $256, R17
	CMP R17, R10
	CSEL LT, R10, R17, R17
	SUB R17, R10, R10
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	SUBS $4, R17
	BLT remain
raw:
	MOVHU 2(POS), R13
	MOVHU 4(POS), R14
	MOVHU 6(POS), R15
	MOVHU.P 8(POS), R12
	FMOVS (R0)(R12<<2), F24
	FMOVS (R0)(R13<<2), F25
	FMOVS (R0)(R14<<2), F26
	FMOVS (R0)(R15<<2), F27
	WORD $0x0e381042 // SADDW V2.8H, V2.8H, V24.8B
	WORD $0x0e391063 // SADDW V3.8H, V3.8H, V25.8B
	WORD $0x0e3a1042 // SADDW V2.8H, V2.8H, V26.8B
	WORD $0x0e3b1063 // SADDW V3.8H, V3.8H, V27.8B
	SUBS $4, R17
	BGE raw
remain:
	VADD V3.H8, V2.H8, V2.H8
	ADDS $4, R17
	BEQ scale
last:
	MOVHU.P 2(POS), R12
	FMOVS (R0)(R12<<2), F24
	WORD $0x0e381042
	SUBS $1, R17
	BNE last
scale:
	WORD $0x0e658040 // SMLAL V0.4S, V2.4H, V5.4H
	CBNZ R10, chunk
write:
	TBZ $31, R9, next
	VADD V1.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
next:
	SUBS $1, R8
	BNE group
	RET
