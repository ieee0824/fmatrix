//go:build !purego

#include "textflag.h"

// n is positive, a multiple of 16. Unaligned slice starts are legal.
TEXT ·add16(SB), NOSPLIT, $0-28
 MOVD dst+0(FP), R0
 MOVD src+8(FP), R1
 MOVD n+16(FP), R2
 MOVWU x+24(FP), R3
 VDUP R3, V4.S4
loop:
 VLD1.P 64(R1), [V0.S4,V1.S4,V2.S4,V3.S4]
 VFADD V4.S4, V0.S4, V0.S4
 VFADD V4.S4, V1.S4, V1.S4
 VFADD V4.S4, V2.S4, V2.S4
 VFADD V4.S4, V3.S4, V3.S4
 VST1.P [V0.S4,V1.S4,V2.S4,V3.S4], 64(R0)
 SUBS $16, R2
 BNE loop
 RET

// dst = base + x * src. dst and base can alias. Round the product
// separately so the scalar tail and vector body agree.
TEXT ·madd16(SB), NOSPLIT, $0-36
 MOVD dst+0(FP), R0
 MOVD base+8(FP), R1
 MOVD src+16(FP), R2
 MOVD n+24(FP), R3
 MOVWU x+32(FP), R4
 VDUP R4, V8.S4
loop:
 VLD1.P 64(R2), [V0.S4,V1.S4,V2.S4,V3.S4]
 VLD1.P 64(R1), [V4.S4,V5.S4,V6.S4,V7.S4]
 VFMUL V8.S4, V0.S4, V0.S4
 VFMUL V8.S4, V1.S4, V1.S4
 VFMUL V8.S4, V2.S4, V2.S4
 VFMUL V8.S4, V3.S4, V3.S4
 VFADD V4.S4, V0.S4, V0.S4
 VFADD V5.S4, V1.S4, V1.S4
 VFADD V6.S4, V2.S4, V2.S4
 VFADD V7.S4, V3.S4, V3.S4
 VST1.P [V0.S4,V1.S4,V2.S4,V3.S4], 64(R0)
 SUBS $16, R3
 BNE loop
 RET
