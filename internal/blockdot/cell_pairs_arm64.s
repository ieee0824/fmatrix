//go:build chainbench && !purego

#include "textflag.h"

// Table lookups use integer registers for mask addresses while input
// data moves through vector registers. One pass over B, no extra copy.
#define LOAD64 \
    VLD1.P 64(R0), [V0.B16, V1.B16, V2.B16, V3.B16]
#define SHARED4 \
    VTBL V31.B16, [V0.B16], V4.B16; \
    VTBL V31.B16, [V1.B16], V5.B16; \
    VTBL V31.B16, [V2.B16], V6.B16; \
    VTBL V31.B16, [V3.B16], V7.B16
#define STORE64 \
    VST1.P [V4.B16, V5.B16, V6.B16, V7.B16], 64(R1)
#define MASK \
    ADD R6<<4, R4, R6; \
    VLD1 (R6), [V31.B16]

TEXT ·transposeCells4(SB),NOSPLIT,$0-48
    PCALIGN $64
    MOVD b+0(FP), R0
    MOVD work+8(FP), R1
    MOVD cells+16(FP), R2
    MOVD codes+24(FP), R3
    MOVD masks+32(FP), R4
    MOVD shift+40(FP), R5
    SUBS $4,R2,R2
    CBZ R5,individual
    CMP $2,R5
    BEQ grouped
    MOVBU (R3),R6
    MASK
    CMP $0,R2
    BLT tail
global:
    LOAD64
    SHARED4
    STORE64
    SUBS $4,R2,R2
    BGE global
    B tail
grouped:
    CMP $0,R2
    BLT lastgroup
group:
    MOVBU.P 1(R3),R6
    LOAD64
    MASK
    SHARED4
    STORE64
    SUBS $4,R2,R2
    BGE group
lastgroup:
    CMN $4,R2
    BEQ done
    MOVBU (R3),R6
    MASK
    B tail
individual:
    CMP $0,R2
    BLT tail
single:
    MOVBU 1(R3),R7
    MOVBU 2(R3),R8
    MOVBU 3(R3),R9
    MOVBU.P 4(R3),R6
    LOAD64
    ADD R6<<4,R4,R6
    ADD R7<<4,R4,R7
    ADD R8<<4,R4,R8
    ADD R9<<4,R4,R9
    VLD1 (R6), [V28.B16]
    VLD1 (R7), [V29.B16]
    VLD1 (R8), [V30.B16]
    VLD1 (R9), [V31.B16]
    VTBL V28.B16, [V0.B16], V4.B16
    VTBL V29.B16, [V1.B16], V5.B16
    VTBL V30.B16, [V2.B16], V6.B16
    VTBL V31.B16, [V3.B16], V7.B16
    STORE64
    SUBS $4,R2,R2
    BGE single
tail:
    ADDS $4,R2,R2
    BEQ done
one:
    VLD1.P 16(R0), [V0.B16]
    CBNZ R5,ready
    MOVBU.P 1(R3),R6
    MASK
ready:
    VTBL V31.B16, [V0.B16], V4.B16
    VST1.P [V4.B16], 16(R1)
    SUBS $1,R2,R2
    BNE one
done:
    RET
