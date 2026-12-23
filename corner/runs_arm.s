//go:build arm.6 && !purego

#include "textflag.h"

// dst already points to the current row or column. The opposite
// offset always completes a valid index. Each list ends at a real
// sentinel slot, so its entire first four words may be loaded.
TEXT ·wordRun(SB),NOSPLIT|NOFRAME,$0-28
	MOVW dst+0(FP), R0
	MOVW slots+4(FP), R1
	MOVW first+8(FP), R2
	MOVW list+12(FP), R3
	MOVW at+16(FP), R4
	MOVW v+20(FP), R5
	MOVW neg+24(FP), R6
	MOVW $24, R7
	ADD R3<<2, R7, R3
wordloop:
	ADD R2<<5, R1, R7
	MOVM.IA (R7), [R8,R9,R11,R12]
	CMP R4, R11
	BLE wordend
	MOVW R12<<2(R0), R11
	MOVW R3<<0(R7), R2
	MULA R5,R9,R11,R11
	MULA R6,R8,R11,R11
	MOVW R11, R12<<2(R0)
	B wordloop
wordend:
	RET

// The first four fields of a compact slot are next, timestamp, offset,
// and packed (level,moment). The final load is from a valid list head
// or an older slot. A32 SMLSDX exchanges the two halves of R9 before
// the signed product difference, accumulating modulo 2^32 into R11.
TEXT ·halfRun(SB),NOSPLIT|NOFRAME,$0-20
	MOVW dst+0(FP), R0
	MOVW slots+4(FP), R1
	MOVW first+8(FP), R2
	MOVW at+12(FP), R4
	MOVW pair+16(FP), R5
halfloop:
	ADD R2<<1, R2, R7
	ADD R7<<3, R1, R7
	MOVM.IA (R7), [R2,R3,R8,R9]
	CMP R4, R3
	BLE halfend
	MOVW R8<<2(R0), R11
	WORD $0xe70bb975 // SMLSDX R11, R5, R9, R11 (Arm syntax)
	MOVW R11, R8<<2(R0)
	B halfloop
halfend:
	RET

// Same data structure and traversal. Each prefix occupies two words.
TEXT ·scaleRun(SB),NOSPLIT|NOFRAME,$0-24
	MOVW dst+0(FP), R0
	MOVW slots+4(FP), R1
	MOVW first+8(FP), R2
	MOVW at+12(FP), R4
	MOVW v+16(FP), R5
	MOVW neg+20(FP), R6
scaleloop:
	ADD R2<<1, R2, R7
	ADD R7<<3, R1, R7
	MOVM.IA (R7), [R2,R3,R8,R9,R12]
	CMP R4, R3
	BLE scaleend
	MOVW R8<<2(R0), R11
	MULA R5,R12,R11,R11
	MULA R6,R9,R11,R11
	MOVW R11, R8<<2(R0)
	B scaleloop
scaleend:
	RET
