//go:build !purego && !armprobe

#include "textflag.h"

// Low vectors are signed H4s in colex order by weight. Neither the
// low table nor the high stack ever reads the final destination.
TEXT ·shelfARM64(SB),NOSPLIT,$0-80
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD low+24(FP),R3
    MOVD high+32(FP),R4
    MOVD tape+40(FP),R6
    MOVD nl+48(FP),R5
    MOVD blocks+56(FP),R19
    MOVD p+64(FP),R7
    MOVD a+72(FP),R20
    MOVD R2,R8
    MOVD.P ZR,8(R8)
shlow:
    MOVWU.P 4(R3),R9
    LSR $24,R9,R10
    ADD R10<<2,R1,R10
    VLD1R (R10),[V0.S4]
    VSXTL V0.B8,V0.H8
    UBFX $13,R9,$11,R11
    AND $8191,R9,R9
    ADD R9<<3,R2,R9
    LSR $1,R11,R12
    CBZ R12,shlone
shlpair:
    FMOVQ.P 16(R9),F1
    VADD V0.H8,V1.H8,V1.H8
    FMOVQ.P F1,16(R8)
    SUBS $1,R12
    BNE shlpair
    TBZ $0,R11,shlnext
shlone:
    FMOVD (R9),F1
    VADD V0.H4,V1.H4,V1.H4
    FMOVD.P F1,8(R8)
shlnext:
    SUBS $1,R5
    BNE shlow


    ADD R7<<2,R1,R21
    // The sum of low columns is needed only when at least one
    // level comes from a complementary weight.
    VEOR V8.B16,V8.B16,V8.B16
    MOVWU (R4),R9
    TBZ $24,R9,shbegin
    MOVD R1,R10
shsum:
    VLD1R (R10),[V1.S4]
    WORD $0x0e211108 // SADDW V8.8H,V8.8H,V1.8B
    ADD $4,R10
    CMP R21,R10
    BLO shsum

// R13 high mask, R14 current weight, R15 lowest selected high bit.
// In taped mode skip the zero mask byte. In implicit mode advance
// by 1, or the least significant one when at the weight ceiling.
shbegin:
    MOVD ZR,R13
    MOVD ZR,R14
    MOVD ZR,R15
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R6,shgroup
    ADD $1,R6
    B shgroup
shnext:
    SUBS $1,R19
    BEQ shret
    CBNZ R6,shtape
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
    B shpush
shtape:
    MOVBU.P 1(R6),R16
    AND $15,R16,R14
    LSR $4,R16,R15
shpush:
    ADD R14<<3,R2,R10
    SUB $8,R10,R12
    VLD1R (R12),[V0.D2]
    ADD R15<<2,R21,R11
    VLD1R (R11),[V1.S4]
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    FMOVD F0,(R10)
    MOVWU (R4)(R14<<2),R9
shgroup:
    UBFX $13,R9,$11,R11
    AND $8191,R9,R10
    ADD R10<<3,R2,R10
    LSR $2,R11,R12
    TBNZ $24,R9,shsub
    TBNZ $25,R9,shsingle
    CBZ R12,shone
shfour:
    VLD1.P 32(R10),[V1.H8,V2.H8]
    WORD $0x0e610003 // SADDL V3.4S,V0.4H,V1.4H
    WORD $0x4e610004
    WORD $0x0e620005
    WORD $0x4e620006
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R12
    BNE shfour
    AND $3,R11
    CBZ R11,shnext
shone:
    FMOVD.P 8(R10),F1
    WORD $0x0e610003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE shone
    B shnext

// The low members are complementary, so traverse them in reverse.
shsub:
    VADD V8.H8,V0.H8,V0.H8
    TBNZ $25,R9,shsingleback
    ADD R11<<3,R10
    CBZ R12,shsubone
shsubfour:
    SUB $32,R10
    VLD1 (R10),[V1.H8,V2.H8]
    WORD $0x4e622003 // SSUBL2 V3.4S,V0.8H,V2.8H
    WORD $0x0e622004
    WORD $0x4e612005
    WORD $0x0e612006
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R12
    BNE shsubfour
    AND $3,R11
    CBZ R11,shnext
shsubone:
    SUB $8,R10
    FMOVD (R10),F1
    WORD $0x0e612003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE shsubone
    B shnext

// Singleton low results are no longer in w: their slots now hold
// the high stack. Use the original low right rows at both ends.
shsingle:
    MOVD R1,R10
shforward:
    FMOVS.P 4(R10),F1
    VSXTL V1.B8,V1.H8
    WORD $0x0e610003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE shforward
    B shnext
shsingleback:
    MOVD R21,R10
shback:
    SUB $4,R10
    FMOVS (R10),F1
    VSXTL V1.B8,V1.H8
    WORD $0x0e612003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE shback
    B shnext
shret:
    RET
