//go:build !purego

#include "textflag.h"
#include "dot.h"
#include "quad.h"

// The four high-row signs describe the base-2 logarithm of the
// number of blocks in a group. The final interval is clipped.
// Explicit codes are used only by the matched benchmark control.
DATA ·signWeights<>+0(SB)/8,$0x0000000200000001
DATA ·signWeights<>+8(SB)/8,$0x0000000800000004
GLOBL ·signWeights<>(SB),RODATA|NOPTR,$16

TEXT ·segmentDot(SB), NOSPLIT, $0-56
 MOVD dst+0(FP),R0
 MOVD data+8(FP),R1
 MOVD x+16(FP),R2
 MOVD explicit+24(FP),R3
 MOVD scales+32(FP),R4
 MOVD strips+40(FP),R5
 MOVD blocks+48(FP),R6
 MOVD $1,R7
 MOVD $·signWeights<>(SB),R8
 VLD1 (R8),[V30.S4]
strip:
 MOVD R6,R9
 MOVD R2,R10
 VEOR V18.B16,V18.B16,V18.B16
 VEOR V19.B16,V19.B16,V19.B16
next:
 VLD1.P 32(R4),[V20.S4,V21.S4]
 CBNZ R3,explicit
 VSSHR $31,V20.S4,V22.S4
 VAND V30.B16,V22.B16,V22.B16
 VADDV V22.S4,V22
 VMOV V22.S[0],R13
 B length
explicit:
 MOVBU.P 1(R3),R13
length:
 LSL R13,R7,R12
 CMP R12,R9
 CSEL LT,R9,R12,R12
 SUB R12,R9,R9
 VEOR V0.B16,V0.B16,V0.B16
 VEOR V1.B16,V1.B16,V1.B16
 VEOR V2.B16,V2.B16,V2.B16
 VEOR V3.B16,V3.B16,V3.B16
 VEOR V4.B16,V4.B16,V4.B16
 VEOR V5.B16,V5.B16,V5.B16
 VEOR V6.B16,V6.B16,V6.B16
 VEOR V7.B16,V7.B16,V7.B16
loop:
 LOAD_QUAD
 SHIFT_QUAD(VSRSHR)
 QUAD_ACC4(8,9,10,11,12,13,14,15)
 SUBS $1,R12
 BNE loop
 SUM_FOUR
 FINISH_QUAD
 VSCVTF V0.S4,V0.S4
 VSCVTF V1.S4,V1.S4
 VFMUL V20.S4,V0.S4,V0.S4
 VFMUL V21.S4,V1.S4,V1.S4
 VFADD V0.S4,V18.S4,V18.S4
 VFADD V1.S4,V19.S4,V19.S4
 CBNZ R9,next
 VST1.P [V18.S4,V19.S4],32(R0)
 SUBS $1,R5
 BNE strip
 RET
