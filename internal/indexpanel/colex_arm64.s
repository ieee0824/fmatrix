//go:build !armprobe && !purego

#include "textflag.h"

// Low 10 bits: positive column <<5 | negative column. SSUBL
// widens signed bytes before subtracting. No read past column n-1.
#define DIFF \
    UBFX $5,R7,$5,R8; \
    AND $31,R7,R9; \
    FMOVS (R1)(R8<<2),F1; \
    FMOVS (R1)(R9<<2),F2; \
    WORD $0x0e222020; \
    VSXTL V0.H4,V0.S4

TEXT ·colexTableARM64(SB),NOSPLIT,$0-32
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD codes+16(FP),R2
    MOVD n+24(FP),R3
ctloop:
    MOVHU.P 2(R2),R7
    DIFF
    FMOVQ.P F0,16(R0)
    SUBS $1,R3
    BNE ctloop
    RET

TEXT ·colexRunsARM64(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD ops+24(FP),R3
    MOVD n+32(FP),R4
    ADD $16,R0,R5
crun:
    LDPW.P 8(R3),(R6,R7)
    ADD R6<<4,R0,R6
    LSR $10,R7,R10
    CBZ R2,crinline
    AND $1023,R7,R8
    ADD R8<<4,R2,R8
    FMOVQ (R8),F0
    B crstart
crinline:
    DIFF
crstart:
    LSR $2,R10,R11
    CBZ R11,crone
crbulk:
    VLD1.P 64(R6),[V1.S4,V2.S4,V3.S4,V4.S4]
    VADD V0.S4,V1.S4,V1.S4
    VADD V0.S4,V2.S4,V2.S4
    VADD V0.S4,V3.S4,V3.S4
    VADD V0.S4,V4.S4,V4.S4
    VST1.P [V1.S4,V2.S4,V3.S4,V4.S4],64(R5)
    SUBS $1,R11
    BNE crbulk
    AND $3,R10,R10
    CBZ R10,crend
crone:
    FMOVQ.P 16(R6),F1
    VADD V0.S4,V1.S4,V1.S4
    FMOVQ.P F1,16(R5)
    SUBS $1,R10
    BNE crone
crend:
    SUBS $1,R4
    BNE crun
    RET

// All rows in a layer are independent. The next layer can read them
// by colex rank, regardless of emission order.
TEXT ·colexTreeARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD w+8(FP),R1
    MOVD ops+16(FP),R2
    MOVD n+24(FP),R3
ctrrow:
    LDPW.P 8(R2),(R4,R5)
    ADD R4<<4,R0,R4
    AND $1023,R5,R6
    ADD R6<<4,R1,R6
    LSR $10,R5,R5
    ADD R5<<4,R0,R5
    FMOVQ (R4),F0
    FMOVQ (R6),F1
    VADD V0.S4,V1.S4,V2.S4
    FMOVQ F2,(R5)
    SUBS $1,R3
    BNE ctrrow
    RET

// Balanced two-lookup reference. The high table follows the low one.
// Build each in binary mask order by doubling a complete prefix.
TEXT ·colexLookupARM64(SB),NOSPLIT,$0-56
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD indices+24(FP),R3
    MOVD m+32(FP),R4
    MOVD l+40(FP),R5
    MOVD q+48(FP),R6
    MOVD R2,R7
clstart:
    MOVD R7,R8
    MOVD.P ZR,8(R7)
    MOVD $1,R9
clbit:
    VLD1R (R1),[V0.S4]
    ADD $4,R1
    VSXTL V0.B8,V0.H8
    MOVD R8,R10
    LSR $1,R9,R11
    CBNZ R11,clpair
    FMOVD.P F0,8(R7)
    B clnext
clpair:
    FMOVQ.P 16(R10),F1
    VADD V0.H8,V1.H8,V1.H8
    FMOVQ.P F1,16(R7)
    SUBS $1,R11
    BNE clpair
clnext:
    LSL $1,R9,R9
    SUBS $1,R5
    BNE clbit
    MOVD R6,R5
    MOVD ZR,R6
    CBNZ R5,clstart

    LSR $1,R4,R5
    CBZ R5,cltail
cltwo:
    LDPW.P 8(R3),(R6,R7)
    AND $65535,R6,R8
    LSR $16,R6,R6
    AND $65535,R7,R9
    LSR $16,R7,R7
    FMOVD (R2)(R8<<3),F0
    FMOVD (R2)(R6<<3),F1
    FMOVD (R2)(R9<<3),F2
    FMOVD (R2)(R7<<3),F3
    WORD $0x0e610004 // SADDL V4.4S,V0.4H,V1.4H
    WORD $0x0e630045 // SADDL V5.4S,V2.4H,V3.4H
    VST1.P [V4.S4,V5.S4],32(R0)
    SUBS $1,R5
    BNE cltwo
cltail:
    TBZ $0,R4,cldone
    MOVWU (R3),R6
    AND $65535,R6,R8
    LSR $16,R6,R6
    FMOVD (R2)(R8<<3),F0
    FMOVD (R2)(R6<<3),F1
    WORD $0x0e610004
    FMOVQ F4,(R0)
cldone:
    RET

// Weight-major low table. Each new interval is a previous prefix plus
// one signed input vector. The table size depends only on the low side.
TEXT ·colexSplitARM64(SB),NOSPLIT,$0-64
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD low+24(FP),R3
    MOVD high+32(FP),R4
    MOVD nl+40(FP),R5
    MOVD nh+48(FP),R6
    MOVD l+56(FP),R7
    MOVD R2,R8
    MOVD.P ZR,8(R8)
cslow:
    MOVWU.P 4(R3),R9
    LSR $24,R9,R10
    ADD R10<<2,R1,R10
    VLD1R (R10),[V0.S4]
    VSXTL V0.B8,V0.H8
    UBFX $13,R9,$11,R11
    AND $8191,R9,R9
    ADD R9<<3,R2,R9
    LSR $1,R11,R12
    CBZ R12,cslone
cslpair:
    FMOVQ.P 16(R9),F1
    VADD V0.H8,V1.H8,V1.H8
    FMOVQ.P F1,16(R8)
    SUBS $1,R12
    BNE cslpair
    TBZ $0,R11,cslnext
cslone:
    FMOVD (R9),F1
    VADD V0.H4,V1.H4,V1.H4
    FMOVD.P F1,8(R8)
cslnext:
    SUBS $1,R5
    BNE cslow

    // R8 is now the root of the high stack. Each record names the
    // depth to replace, a high column, and a contiguous range of lows.
    ADD R7<<2,R1,R1
    MOVD ZR,(R8)
    VEOR V0.B16,V0.B16,V0.B16
cshigh:
    MOVWU.P 4(R4),R9
    UBFX $24,R9,$4,R10
    CBZ R10,csout
    LSR $28,R9,R11
    ADD R10<<3,R8,R10
    SUB $8,R10,R12
    VLD1R (R12),[V0.D2]
    ADD R11<<2,R1,R11
    VLD1R (R11),[V1.S4]
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    FMOVD F0,(R10)
csout:
    UBFX $13,R9,$11,R11
    CBZ R11,cshnext
    AND $8191,R9,R9
    ADD R9<<3,R2,R9
    LSR $2,R11,R12
    CBZ R12,cshone
cshbulk:
    VLD1.P 32(R9),[V1.H8,V2.H8]
    WORD $0x0e610003 // SADDL  V3.4S,V0.4H,V1.4H
    WORD $0x4e610004 // SADDL2 V4.4S,V0.8H,V1.8H
    WORD $0x0e620005 // SADDL  V5.4S,V0.4H,V2.4H
    WORD $0x4e620006 // SADDL2 V6.4S,V0.8H,V2.8H
    VST1.P [V3.S4,V4.S4,V5.S4,V6.S4],64(R0)
    SUBS $1,R12
    BNE cshbulk
    AND $3,R11,R11
    CBZ R11,cshnext
cshone:
    FMOVD.P 8(R9),F1
    WORD $0x0e610003
    FMOVQ.P F3,16(R0)
    SUBS $1,R11
    BNE cshone
cshnext:
    SUBS $1,R6
    BNE cshigh
    RET
