// Shared descriptor reader. Timing schedules of a single table format
// differ only in whole groups. ZIP_PAIRS also changes B and both tails.
	PCALIGN $64
	MOVD b+0(FP), R0
	MOVD dst+8(FP), R1
	MOVD desc+16(FP), R2
	MOVD items+24(FP), R3
	MOVD row+32(FP), R4
	MOVD extras+40(FP), R5
	MOVD m+48(FP), R6
	MOVD segments+56(FP), R7
#ifdef ZIP_PAIRS
	MOVD $·zipWeightOrder<>(SB), R8
	VLD1 (R8), [V31.B16]
#else
#ifdef VECTOR_WORDS
	MOVD $·decodeMasks<>(SB), R8
	VLD1 (R8), [V29.B16, V30.B16, V31.B16]
#else
	MOVD $·pairOrder<>(SB), R8
	VLD1 (R8), [V31.B16]
#endif
#endif
row:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	MOVD R0, R8
	MOVD R7, R9
segment:
	MOVWU.P 4(R2), R10
	CBZ R10, emit
	MOVD R10, R11
	TBZ $31, R10, sparse
	TBZ $30, R10, dense
	MOVWU.P 4(R5), R11
sparse:
#ifdef OCTET_PREFIX
#include "base8_loop_arm64.h"
#endif
#ifdef FRAME_ROWS
#include "frame_loop_arm64.h"
#else
	SUBS $4, R11, R11
	BLT rest
#ifdef ZIP_PAIRS
#include "zip_groups_arm64.h"
#else
#ifdef VECTOR_WORDS
#include "dot_vector_arm64.h"
#else
#ifdef BENCH_GROUPS
#include "dot_groups_arm64.h"
#else
loop4:
	EXCEPTION
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e301 // SDOT V1.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e302 // SDOT V2.4S, V24.16B, V16.4B[0]
	EXCEPTION
	WORD $0x4f90e303 // SDOT V3.4S, V24.16B, V16.4B[0]
	SUBS $4, R11, R11
	BGE loop4
#endif
#endif
#endif
rest:
	ADDS $4, R11, R11
	BEQ seen
loop1:
#ifdef ZIP_PAIRS
	MOVWU.P 4(R3), R13
	LSR $20, R13, R14
	FMOVD (R8)(R14<<3), F24
	AND $65535, R13, R13
	FMOVD R13, F16
	VZIP1 V24.H8, V24.H8, V24.H8
#else
	EXCEPTION
#endif
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	SUBS $1, R11, R11
	BNE loop1
#endif
seen:
	TBZ $31, R10, emit
dense:
	UBFX $16, R10, $12, R12
	ADD R12<<3, R8, R12
run:
	AND $65535, R10, R11
block:
	VLD1.P 16(R4), [V17.B16]
#ifdef ZIP_PAIRS
	// Each D register contains both rows of a pair for all four
	// columns. Fuse even halves from adjacent cells, then odd halves.
	VLD1.P 64(R12), [V20.B16, V21.B16, V22.B16, V23.B16]
	VZIP1 V21.H8, V20.H8, V24.H8
	VZIP2 V21.H8, V20.H8, V25.H8
	VZIP1 V23.H8, V22.H8, V26.H8
	VZIP2 V23.H8, V22.H8, V27.H8
#else
	VLD1.P 64(R12), [V24.B16, V25.B16, V26.B16, V27.B16]
#endif
	VTBL V31.B16, [V17.B16], V16.B16
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
	SUBS $8, R11, R11
	BGT block
	BLT more
emit:
	ADD $32768, R8, R8
	SUBS $1, R9, R9
	BNE segment
	VADD V1.S4, V0.S4, V0.S4
	VADD V3.S4, V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R1)
	SUBS $1, R6, R6
	BNE row
	RET
more:
	MOVWU.P 4(R5), R10
	ADD R10>>17, R12, R12
	B run
