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

// Read DFS ranks in output order. The unsigned comparison rank-lo <
// width selects [lo,lo+width), including wraparound below lo.
TEXT ·interval16(SB), NOSPLIT, $0-48
 MOVD dst+0(FP), R0
 MOVD base+8(FP), R1
 MOVD rank+16(FP), R2
 MOVD n+24(FP), R3
 MOVWU lo+32(FP), R4
 MOVWU width+36(FP), R5
 MOVWU inside+40(FP), R6
 MOVWU outside+44(FP), R7
 VDUP R4, V8.S4
 VDUP R5, V9.S4
 VDUP R6, V10.S4
 VDUP R7, V11.S4
loop:
 VLD1.P 64(R2), [V0.S4,V1.S4,V2.S4,V3.S4]
 VSUB V8.S4, V0.S4, V0.S4
 VSUB V8.S4, V1.S4, V1.S4
 VSUB V8.S4, V2.S4, V2.S4
 VSUB V8.S4, V3.S4, V3.S4
 VLD1.P 64(R1), [V4.S4,V5.S4,V6.S4,V7.S4]
 VCMHI V0.S4, V9.S4, V0.S4
 VCMHI V1.S4, V9.S4, V1.S4
 VCMHI V2.S4, V9.S4, V2.S4
 VCMHI V3.S4, V9.S4, V3.S4
 VBSL V11.B16, V10.B16, V0.B16
 VBSL V11.B16, V10.B16, V1.B16
 VBSL V11.B16, V10.B16, V2.B16
 VBSL V11.B16, V10.B16, V3.B16
 VFADD V4.S4, V0.S4, V0.S4
 VFADD V5.S4, V1.S4, V1.S4
 VFADD V6.S4, V2.S4, V2.S4
 VFADD V7.S4, V3.S4, V3.S4
 VST1.P [V0.S4,V1.S4,V2.S4,V3.S4], 64(R0)
 SUBS $16, R3
 BNE loop
 RET
