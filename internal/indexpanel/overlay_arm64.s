//go:build !purego && !armprobe

#include "textflag.h"

// V9 holds four copies of the pivot bytes, V10 the signed halfwords.
// Levels may overwrite a scratch level after its last use. R8 points
// at the next write, R13 at the start of the source for this level.
TEXT ·overlayARM64(SB),NOSPLIT,$0-88
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD low+24(FP),R3
    MOVD starts+32(FP),R6
    MOVD high+40(FP),R4
    MOVD stack+48(FP),R22
    MOVD nl+56(FP),R5
    MOVD blocks+64(FP),R19
    MOVD p+72(FP),R7
    MOVD a+80(FP),R20
    ADD R7<<2,R1,R21
    SUB $4,R21,R10
    VLD1R (R10),[V9.S4]
    VSXTL V9.B8,V10.H8
    MOVHU (R6),R8
    ADD R8<<3,R2,R8
    MOVD ZR,(R8)
ovlow:
    MOVHU.P 2(R3),R9
    TBZ $15,R9,ovchunk
    MOVHU.P 2(R6),R13
    MOVHU (R6),R8
    ADD R13<<3,R2,R13
    ADD R8<<3,R2,R8
ovchunk:
    UBFX $11,R9,$4,R10
    ADD R10<<2,R1,R10
    VLD1R (R10),[V0.S4]
    WORD $0x0e292000 // SSUBL V0.8H,V0.8B,V9.8B
    AND $2047,R9,R11
    MOVD R13,R9
    LSR $1,R11,R12
    CBZ R12,ovlone
ovlpair:
    FMOVQ.P 16(R9),F1
    VADD V0.H8,V1.H8,V1.H8
    FMOVQ.P F1,16(R8)
    SUBS $1,R12
    BNE ovlpair
    TBZ $0,R11,ovlnext
ovlone:
    FMOVD (R9),F1
    VADD V0.H4,V1.H4,V1.H4
    FMOVD.P F1,8(R8)
ovlnext:
    SUBS $1,R5
    BNE ovlow

    VDUP R20,V11.H8
    WORD $0x4e6b9d40 // MUL V0.8H,V10.8H,V11.8H
    FMOVD F0,(R22)
    VEOR V8.B16,V8.B16,V8.B16
    LSR $1,R7,R10
    CMP R10,R20
    BLS ovbegin
    MOVD R1,R10
    SUB $4,R21,R11
ovsum:
    VLD1R (R10),[V1.S4]
    WORD $0x0e292021 // SSUBL V1.8H,V1.8B,V9.8B
    VADD V1.H8,V8.H8,V8.H8
    ADD $4,R10
    CMP R11,R10
    BLO ovsum
ovbegin:
    MOVD ZR,R13
    MOVD ZR,R14
    MOVD ZR,R15
    B ovgroup
ovnext:
    SUBS $1,R19
    BEQ ovret
    CMP R20,R14
    CSEL EQ,R15,ZR,R16
    MOVD $1,R17
    LSL R16,R17,R17
    ADD R17,R13
    RBIT R13,R15
    CLZ R15,R15
    ADD $1,R14
    ADD R16,R14
    SUB R15,R14
    ADD R14<<3,R22,R10
    SUB $8,R10,R12
    VLD1R (R12),[V0.D2]
    ADD R15<<2,R21,R11
    VLD1R (R11),[V1.S4]
    WORD $0x0e292021 // SSUBL V1.8H,V1.8B,V9.8B
    VADD V1.H8,V0.H8,V0.H8
    FMOVD F0,(R10)
ovgroup:
    MOVWU (R4)(R14<<2),R9
    CBZ R9,ovnext
    UBFX $13,R9,$12,R11
    AND $8191,R9,R10
    ADD R10<<3,R2,R10
    LSR $2,R11,R12
    TBNZ $25,R9,ovsub
    CBZ R12,ovone
ovfour:
    VLD1.P 32(R10),[V1.H8,V2.H8]
    WORD $0x0e610003 // SADDL V3.4S,V0.4H,V1.4H
    WORD $0x4e610004
    WORD $0x0e620005
    WORD $0x4e620006
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R12
    BNE ovfour
    AND $3,R11
    CBZ R11,ovnext
ovone:
    FMOVD.P 8(R10),F1
    WORD $0x0e610003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE ovone
    B ovnext

// The low members are complementary, so traverse them in reverse.
ovsub:
    VADD V8.H8,V0.H8,V0.H8
    ADD R11<<3,R10
    CBZ R12,ovsubone
ovsubfour:
    SUB $32,R10
    VLD1 (R10),[V1.H8,V2.H8]
    WORD $0x4e622003 // SSUBL2 V3.4S,V0.8H,V2.8H
    WORD $0x0e622004
    WORD $0x4e612005
    WORD $0x0e612006
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R12
    BNE ovsubfour
    AND $3,R11
    CBZ R11,ovnext
ovsubone:
    SUB $8,R10
    FMOVD (R10),F1
    WORD $0x0e612003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE ovsubone
    B ovnext
ovret:
    RET
