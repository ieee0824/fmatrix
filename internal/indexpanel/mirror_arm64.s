//go:build !purego && (!armprobe || mirrorprobe)

#include "textflag.h"

// Widen adjacent signed columns before subtracting. Four bytes
// per load, including when the last column ends at a page boundary.
#define MDIF \
    FMOVS 4(R9),F1; \
    FMOVS (R9),F2; \
    WORD $0x0e222020; \
    VSXTL V0.H4,V0.S4

TEXT ·mirrorARM64(SB),NOSPLIT,$0-56
    MOVD dst+0(FP),R0
    ADD $16,R0
    MOVD b+8(FP),R1
    MOVD w+16(FP),R2
    MOVD tape+24(FP),R3
    MOVD words+32(FP),R4
    ADD R4<<2,R3,R4
    MOVD deltas+40(FP),R5
    CBZ R5,mread
    MOVD R1,R9
    MOVD R2,R10
mtable:
    MDIF
    FMOVQ.P F0,16(R10)
    ADD $4,R9
    SUBS $1,R5
    BNE mtable
mread:
    MOVWU.P 4(R3),R6
    LSR $7,R6,R7
    TBNZ $6,R6,mspecial
    AND $31,R6,R8
    CBZ R2,minline
    ADD R8<<4,R2,R9
    FMOVQ (R9),F0
    B mtype
minline:
    ADD R8<<2,R1,R9
    MDIF
mtype:
    TBNZ $5,R6,mseed
    SUB R7<<4,R0,R10
    LSR $2,R7,R11
    CBZ R11,mone
mbulk:
    VLD1.P 64(R10),[V1.S4,V2.S4,V3.S4,V4.S4]
    VADD V0.S4,V1.S4,V1.S4
    VADD V0.S4,V2.S4,V2.S4
    VADD V0.S4,V3.S4,V3.S4
    VADD V0.S4,V4.S4,V4.S4
    VST1.P [V1.S4,V2.S4,V3.S4,V4.S4],64(R0)
    SUBS $1,R11
    BNE mbulk
    AND $3,R7
    CBZ R7,mnext
mone:
    FMOVQ.P 16(R10),F1
    VADD V0.S4,V1.S4,V1.S4
    FMOVQ.P F1,16(R0)
    SUBS $1,R7
    BNE mone
mnext:
    CMP R4,R3
    BLO mread
    RET

// First child = a positive update, or W + the last column (n=2a).
// K = first child + last parent. The next parent is two rows back.
mspecial:
    MOVD extra+48(FP),R9
    FMOVQ (R9),F1
    B msum
mseed:
    MOVWU.P 4(R3),R9
    SUB R9<<4,R0,R9
    FMOVQ (R9),F1
    VADD V0.S4,V1.S4,V1.S4
msum:
    FMOVQ -16(R0),F2
    VADD V2.S4,V1.S4,V0.S4
    SUB $32,R0,R10
    FMOVQ.P F1,16(R0)
    SUB $1,R7
    LSR $2,R7,R11
    CBZ R11,mback
mreverse:
    SUB $48,R10,R9
    VLD1 (R9),[V1.S4,V2.S4,V3.S4,V4.S4]
    SUB $64,R10
    VSUB V4.S4,V0.S4,V5.S4
    VSUB V3.S4,V0.S4,V6.S4
    VSUB V2.S4,V0.S4,V7.S4
    VSUB V1.S4,V0.S4,V8.S4
    VST1.P [V5.S4,V6.S4,V7.S4,V8.S4],64(R0)
    SUBS $1,R11
    BNE mreverse
    AND $3,R7
    CBZ R7,mnext
mback:
    FMOVQ.P -16(R10),F1
    VSUB V1.S4,V0.S4,V1.S4
    FMOVQ.P F1,16(R0)
    SUBS $1,R7
    BNE mback
    B mnext
