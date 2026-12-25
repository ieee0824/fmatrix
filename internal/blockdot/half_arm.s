//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// Same register roles and control flow as panel_arm.s. The experiment
// changes only the right representation and the operations to consume it.
#define INIT \
	MOVW b+0(FP), R0; \
	MOVW $0, R3; \
	MOVW $0, R4; \
	MOVW $0, R5; \
	MOVW $0, R6
#define WEIGHT4 \
	WORD $0xe68ee41e; \
	WORD $0xe68fe07e
#define ACC4 \
	WORD $0xe703371e; \
	WORD $0xe704481e; \
	WORD $0xe705591e; \
	WORD $0xe7066b1e

// (a0,a1,b0,b1) and (a2,a3,b2,b3). No sign extension at formation.
#define PACK8 \
	WORD $0xe6846815; \
	WORD $0xe6857854; \
	MOVM.IA.W [R6,R7], (R2)

TEXT ·halfTable4(SB),NOSPLIT|NOFRAME,$0-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R2
	MOVW n+8(FP), R3
dense:
	MOVW (R0), R4
	MOVW 8(R0), R5
	PACK8
	MOVW 4(R0), R4
	MOVW 12(R0), R5
	PACK8
	ADD $16, R0
	SUB.S $1, R3
	BNE dense
	RET

// A common call for all three formats. The raw case only returns.
TEXT ·halfNoTable4(SB),NOSPLIT|NOFRAME,$0-12
	RET

// SXTB16 and SXTB16 ROR #8 in each word.
#define EXPAND8 \
	WORD $0xe68f7079; \
	WORD $0xe68f8479; \
	WORD $0xe68f907b; \
	WORD $0xe68fb47b

#define OFFSET4 \
	MOVW.P 4(R1), R14; \
	ADD R14>>17, R0, R12; \
	MOVM.IA (R12), [R9,R11]; \
	EXPAND8; \
	WEIGHT4; \
	ACC4

#define DENSE4 \
	MOVW.P 4(R1), R12; \
	WORD $0xe68fe07c; \
	MOVM.IA.W (R0), [R9,R11]; \
	EXPAND8; \
	ACC4; \
	WORD $0xe68fe47c; \
	MOVM.IA.W (R0), [R9,R11]; \
	EXPAND8; \
	ACC4

#define HALF_ROWS
TEXT ·halfRows4(SB),NOSPLIT,$24-28
#include "stream_rows_arm.h"
#define TABLE_SEGMENTS
TEXT ·halfSegments4(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef TABLE_SEGMENTS

// Raw byte offset = 8*u-4*(u&1), for pair (0,2) or (1,3).
// Bit 20 supplies the parity. No data-dependent branch is needed.
#undef OFFSET4
#undef DENSE4
#define INTERLEAVE \
	WORD $0xe6879818; \
	WORD $0xe688b857; \
	EXPAND8
#define OFFSET4 \
	MOVW.P 4(R1), R14; \
	ADD R14>>17, R0, R12; \
	TST $0x100000, R14; \
	SUB.NE $4, R12; \
	MOVW (R12), R7; \
	MOVW 8(R12), R8; \
	INTERLEAVE; \
	WEIGHT4; \
	ACC4
#define DENSE4 \
	MOVW.P 4(R1), R12; \
	WORD $0xe68fe07c; \
	MOVW (R0), R7; \
	MOVW 8(R0), R8; \
	INTERLEAVE; \
	ACC4; \
	WORD $0xe68fe47c; \
	MOVW 4(R0), R7; \
	MOVW 12(R0), R8; \
	ADD $16, R0; \
	INTERLEAVE; \
	ACC4

TEXT ·rawPairRows4(SB),NOSPLIT,$24-28
#include "stream_rows_arm.h"
#define TABLE_SEGMENTS
TEXT ·rawPairSegments4(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
