//go:build !armprobe && !purego

#include "textflag.h"

// The nominal result can exceed int16. Wrap before sign extension.
TEXT ·digitCrossARM64(SB),NOSPLIT,$0-40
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
    VADD V0.H8,V1.H8,V1.H8
    VADD V0.H8,V2.H8,V2.H8
    VSXTL V1.H4,V3.S4
    VSXTL2 V1.H8,V4.S4
    VSXTL V2.H4,V5.S4
    VSXTL2 V2.H8,V6.S4
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R7
    BNE crfour
crremainder:
    MOVD R4,R8
    CBZ R8,crnext
crone:
    FMOVD.P 8(R6),F1
    VADD V0.H4,V1.H4,V1.H4
    VSXTL V1.H4,V3.S4
    FMOVQ.P F3,16(R0)
    SUBS $1,R8
    BNE crone
crnext:
    SUBS $1,R3
    BNE crhead
    RET

// Pair two rows of low halfwords. UZP1 takes the even 16-bit lanes
// from both Q registers. Repeat each correction across both rows.
TEXT ·digitPatchARM64(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD x+8(FP),R1
    MOVD n+16(FP),R2
    VDUP R1,V0.D2
    LSR $1,R2,R3
    MOVD R0,R4
dppair:
    VLD1.P 32(R0),[V1.S4,V2.S4]
    WORD $0x4e421823 // UZP1 V3.8H,V1.8H,V2.8H
    VADD V3.H8,V0.H8,V3.H8
    VSXTL V3.H4,V4.S4
    VSXTL2 V3.H8,V5.S4
    VST1.P [V4.S4,V5.S4],32(R4)
    SUBS $1,R3
    BNE dppair
    TBZ $0,R2,dpdone
    FMOVQ (R0),F1
    WORD $0x4e411823 // UZP1 V3.8H,V1.8H,V1.8H
    VADD V3.H4,V0.H4,V3.H4
    VSXTL V3.H4,V4.S4
    FMOVQ F4,(R4)
dpdone:
    RET
