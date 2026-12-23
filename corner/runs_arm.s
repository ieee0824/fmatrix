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
