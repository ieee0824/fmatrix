//go:build !purego

#include "textflag.h"

// One table lookup returns one signed byte for sixteen independent
// output rows. V0..V15 contain four columns for each of four 8-row
// groups. ARM64 SADDW/SADDW2 widen before summing. There are at most
// 256 real terms per row, including the exact -32768 endpoint.
TEXT ·tableRows(SB),NOSPLIT,$0-56
#include "table_rows_arm64.h"

// A stride of degree column bytes per row. Keep four independent
// chains in the main loop to avoid serializing loads on an accumulator.
TEXT ·indexRows(SB),NOSPLIT,$0-40
	MOVD dst+0(FP), R0
	MOVD b+8(FP), R1
	MOVD cols+16(FP), R2
	MOVD rows+24(FP), R3
	MOVD degree+32(FP), R4
row:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	SUBS $4, R4, R5
	BLT tail
four:
	MOVBU 1(R2), R7
	MOVBU 2(R2), R8
	MOVBU 3(R2), R9
	MOVBU.P 4(R2), R6
	FMOVS (R1)(R6<<2), F16
	FMOVS (R1)(R7<<2), F17
	FMOVS (R1)(R8<<2), F18
	FMOVS (R1)(R9<<2), F19
	WORD $0x0e301000 // SADDW V0.8H, V0.8H, V16.8B
	WORD $0x0e311021 // SADDW V1.8H, V1.8H, V17.8B
	WORD $0x0e321042 // SADDW V2.8H, V2.8H, V18.8B
	WORD $0x0e331063 // SADDW V3.8H, V3.8H, V19.8B
	SUBS $4, R5
	BGE four
	VADD V1.H8, V0.H8, V0.H8
	VADD V3.H8, V2.H8, V2.H8
	VADD V2.H8, V0.H8, V0.H8
tail:
	ADDS $4, R5
	BEQ done
single:
	MOVBU.P 1(R2), R6
	FMOVS (R1)(R6<<2), F16
	WORD $0x0e301000 // SADDW V0.8H, V0.8H, V16.8B
	SUBS $1, R5
	BNE single
done:
	VSXTL V0.H4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS $1, R3
	BNE row
	RET
