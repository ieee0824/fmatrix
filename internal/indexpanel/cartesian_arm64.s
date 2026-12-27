//go:build !armprobe && !purego

#include "textflag.h"

// out[i] = src[i] + delta. All four int32 components stay separate.
TEXT ·cartSpreadARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD delta+16(FP),R2
    MOVD n+24(FP),R3
    FMOVQ (R2),F0
    LSR $2,R3,R4
    CBZ R4,spremainder
spfour:
    VLD1.P 64(R1),[V1.S4,V2.S4,V3.S4,V4.S4]
    VADD V0.S4,V1.S4,V5.S4
    VADD V0.S4,V2.S4,V6.S4
    VADD V0.S4,V3.S4,V7.S4
    VADD V0.S4,V4.S4,V8.S4
    VST1.P [V5.S4,V6.S4,V7.S4,V8.S4],64(R0)
    SUBS $1,R4
    BNE spfour
spremainder:
    AND $3,R3,R3
    CBZ R3,spdone
spone:
    FMOVQ.P 16(R1),F1
    VADD V0.S4,V1.S4,V2.S4
    FMOVQ.P F2,16(R0)
    SUBS $1,R3
    BNE spone
spdone:
    RET

// One left halfword vector broadcast into both halves. The low/high
// signed widening adds emit consecutive rows without a horizontal sum.
TEXT ·cartCrossARM64(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD left+8(FP),R1
    MOVD right+16(FP),R2
    MOVD m+24(FP),R3
    MOVD n+32(FP),R4
    LSR $2,R4,R5
    AND $3,R4,R4
crhead:
    VLD1R (R1),[V0.D2]
    ADD $8,R1
    MOVD R2,R6
    MOVD R5,R7
    CBZ R7,crremainder
crfour:
    VLD1.P 32(R6),[V1.H8,V2.H8]
    WORD $0x0e610003 // SADDL  V3.4S,V0.4H,V1.4H
    WORD $0x4e610004 // SADDL2 V4.4S,V0.8H,V1.8H
    WORD $0x0e620005 // SADDL  V5.4S,V0.4H,V2.4H
    WORD $0x4e620006 // SADDL2 V6.4S,V0.8H,V2.8H
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R7
    BNE crfour
crremainder:
    MOVD R4,R8
    CBZ R8,crnext
crone:
    FMOVD.P 8(R6),F1
    WORD $0x0e610003
    FMOVQ.P F3,16(R0)
    SUBS $1,R8
    BNE crone
crnext:
    SUBS $1,R3
    BNE crhead
    RET
