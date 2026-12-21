//go:build arm.6 && !purego

#include "textflag.h"

// ARM1176 VFPv2. Eight independent scalar accumulators, no NEON or VFPv4.
// B has eight columns. The Go caller chooses the left or right four.
TEXT ·vfp2x4(SB),NOSPLIT,$0-20
 MOVW c+0(FP), R0
 MOVW a+4(FP), R1
 MOVW b+8(FP), R2
 MOVW k+12(FP), R3
 MOVW stride+16(FP), R4
 ADD R0, R4
 ADD R3<<2, R1, R5
 MOVF 0(R0), F0
 MOVF 4(R0), F1
 MOVF 8(R0), F2
 MOVF 12(R0), F3
 MOVF 0(R4), F4
 MOVF 4(R4), F5
 MOVF 8(R4), F6
 MOVF 12(R4), F7
loop:
 MOVF (R1), F8
 MOVF (R5), F9
 MOVF 0(R2), F11
 MOVF 4(R2), F12
 MOVF 8(R2), F13
 MOVF 12(R2), F14
 ADD $4, R1
 ADD $4, R5
 ADD $32, R2
 MULAF F8, F11, F0
 MULAF F9, F11, F4
 MULAF F8, F12, F1
 MULAF F9, F12, F5
 MULAF F8, F13, F2
 MULAF F9, F13, F6
 MULAF F8, F14, F3
 MULAF F9, F14, F7
 SUB.S $1, R3
 BNE loop
 MOVF F0, 0(R0)
 MOVF F1, 4(R0)
 MOVF F2, 8(R0)
 MOVF F3, 12(R0)
 MOVF F4, 0(R4)
 MOVF F5, 4(R4)
 MOVF F6, 8(R4)
 MOVF F7, 12(R4)
 RET
