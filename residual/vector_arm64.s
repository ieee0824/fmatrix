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

// Return the first unequal 16-word block and a 4-bit mask per word.
// All comparisons are on bits. n is positive and a multiple of 16.
// When y=x-1, constant runs require reading only x and the initial
// predecessor. On a changed block, compare the real adjacent pairs.
TEXT ·changed16(SB), NOSPLIT, $0-48
 MOVD x+0(FP), R0
 MOVD y+8(FP), R1
 MOVD n+16(FP), R2
 MOVD adjacent+24(FP), R3
 MOVD R2,R4
 CBZ R3,ordinary
 VLD1R (R1),[V4.S4]
constant:
 VLD1.P 64(R0),[V0.S4,V1.S4,V2.S4,V3.S4]
 VCMEQ V0.S4,V4.S4,V8.S4
 VCMEQ V1.S4,V4.S4,V9.S4
 VCMEQ V2.S4,V4.S4,V10.S4
 VCMEQ V3.S4,V4.S4,V11.S4
 VAND V8.B16,V9.B16,V12.B16
 VAND V10.B16,V11.B16,V13.B16
 VAND V12.B16,V13.B16,V12.B16
 VMOV V12.D[0],R5
 VMOV V12.D[1],R6
 AND R5,R6,R6
 CMN $1,R6
 BNE adjacentBlock
 SUBS $16,R2
 BNE constant
 B allEqual
adjacentBlock:
 SUB $68,R0,R1
 VLD1 (R1),[V4.S4,V5.S4,V6.S4,V7.S4]
 VCMEQ V0.S4,V4.S4,V8.S4
 VCMEQ V1.S4,V5.S4,V9.S4
 VCMEQ V2.S4,V6.S4,V10.S4
 VCMEQ V3.S4,V7.S4,V11.S4
 B mask
ordinary:
 VLD1.P 64(R0),[V0.S4,V1.S4,V2.S4,V3.S4]
 VLD1.P 64(R1),[V4.S4,V5.S4,V6.S4,V7.S4]
 VCMEQ V0.S4,V4.S4,V8.S4
 VCMEQ V1.S4,V5.S4,V9.S4
 VCMEQ V2.S4,V6.S4,V10.S4
 VCMEQ V3.S4,V7.S4,V11.S4
 VAND V8.B16,V9.B16,V12.B16
 VAND V10.B16,V11.B16,V13.B16
 VAND V12.B16,V13.B16,V12.B16
 VMOV V12.D[0],R5
 VMOV V12.D[1],R6
 AND R5,R6,R6
 CMN $1,R6
 BNE mask
 SUBS $16,R2
 BNE ordinary
allEqual:
 MOVD R4,skip+32(FP)
 MOVD ZR,mask+40(FP)
 RET
mask:
 VUZP1 V9.H8,V8.H8,V8.H8
 VUZP1 V11.H8,V10.H8,V10.H8
 VUZP1 V10.B16,V8.B16,V8.B16
 VSHRN $4,V8.H8,V8.B8
 VMOV V8.D[0],R5
 MVN R5,R5
 SUB R2,R4,R4
 MOVD R4,skip+32(FP)
 MOVD R5,mask+40(FP)
 RET

// Each bit records whether a word is identical in the two input
// streams. Pairwise additions pack the comparison bytes in groups of
// eight. No branch depends on the distribution of differences.
#define MATCH16(V) \
 VLD1.P 64(R1),[V0.S4,V1.S4,V2.S4,V3.S4]; \
 VCMEQ V0.S4,V4.S4,V8.S4; \
 VCMEQ V1.S4,V5.S4,V9.S4; \
 VCMEQ V2.S4,V6.S4,V10.S4; \
 VCMEQ V3.S4,V7.S4,V11.S4; \
 VUZP1 V9.H8,V8.H8,V8.H8; \
 VUZP1 V11.H8,V10.H8,V10.H8; \
 VUZP1 V10.B16,V8.B16,V8.B16; \
 VAND V8.B16,V12.B16,V.B16

// n is positive and divisible by 64. When repeat != 0 only the
// scalar pointed to by y is used.
TEXT ·rowMasks(SB), NOSPLIT, $0-40
 MOVD dst+0(FP), R0
 MOVD x+8(FP), R1
 MOVD y+16(FP), R2
 MOVD n+24(FP), R3
 MOVD repeat+32(FP), R4
 MOVD $0x8040201008040201,R5
 VMOV R5,V12.D2
 CBZ R4,maskRefs
 VLD1R (R2),[V4.S4]
 VMOV V4.B16,V5.B16
 VMOV V4.B16,V6.B16
 VMOV V4.B16,V7.B16
maskSingle:
 MATCH16(V16)
 MATCH16(V17)
 MATCH16(V18)
 MATCH16(V19)
 B compact
maskRefs:
 VLD1.P 64(R2),[V4.S4,V5.S4,V6.S4,V7.S4]
 MATCH16(V16)
 VLD1.P 64(R2),[V4.S4,V5.S4,V6.S4,V7.S4]
 MATCH16(V17)
 VLD1.P 64(R2),[V4.S4,V5.S4,V6.S4,V7.S4]
 MATCH16(V18)
 VLD1.P 64(R2),[V4.S4,V5.S4,V6.S4,V7.S4]
 MATCH16(V19)
compact:
 VADDP V17.B16,V16.B16,V16.B16
 VADDP V19.B16,V18.B16,V18.B16
 VADDP V18.B16,V16.B16,V16.B16
 VADDP V16.B16,V16.B16,V16.B16
 VST1.P [V16.B8],8(R0)
 SUBS $64,R3
 BEQ masksDone
 CBZ R4,maskRefs
 B maskSingle
masksDone:
 RET
#undef MATCH16
