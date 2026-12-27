//go:build arm.6 && !purego && (!armprobe || mirrorprobe)

#include "textflag.h"

// R5 = b + 4*column. No unaligned word loads. R10 is g.
#define MDIF \
    MOVBS 4(R5),R8; MOVBS (R5),R4; SUB R4,R8; \
    MOVBS 5(R5),R9; MOVBS 1(R5),R4; SUB R4,R9; \
    MOVBS 6(R5),R11; MOVBS 2(R5),R4; SUB R4,R11; \
    MOVBS 7(R5),R12; MOVBS 3(R5),R4; SUB R4,R12

#define MADD \
    MOVM.IA.W (R1),[R4-R7]; \
    ADD R8,R4; ADD R9,R5; ADD R11,R6; ADD R12,R7; \
    MOVM.IA.W [R4-R7],(R0)

#define MSUB \
    MOVM.IA (R1),[R4-R7]; SUB $16,R1; \
    SUB R4,R8,R4; SUB R5,R9,R5; SUB R6,R11,R6; SUB R7,R12,R7; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·mirrorARM(SB),NOSPLIT,$4-28
    MOVW dst+0(FP),R0
    ADD $16,R0
    MOVW tape+12(FP),R3
    MOVW words+16(FP),R14
    MOVW deltas+20(FP),R2
    CMP $0,R2
    BEQ mread
    MOVW w+8(FP),R1
    MOVW b+4(FP),R5
mtable:
    MDIF
    MOVM.IA.W [R8,R9,R11,R12],(R1)
    ADD $4,R5
    SUB.S $1,R2
    BNE mtable
mread:
    MOVW.P 4(R3),R2
    TST $64,R2
    BNE mspecial
    AND $31,R2,R6
    MOVW w+8(FP),R5
    CMP $0,R5
    BEQ minline
    ADD R6<<4,R5
    MOVM.IA (R5),[R8,R9,R11,R12]
    B mtype
minline:
    MOVW b+4(FP),R5
    ADD R6<<2,R5
    MDIF
mtype:
    TST $32,R2
    BNE mseed
    MOVW R2>>7,R2
    SUB R2<<4,R0,R1
    SUB.S $4,R2
    BLT mtail
mbulk:
    MADD
    MADD
    MADD
    MADD
    SUB.S $4,R2
    BGE mbulk
mtail:
    ADD.S $4,R2
    BEQ mnext
mone:
    MADD
    SUB.S $1,R2
    BNE mone
mnext:
    SUB.S $1,R14
    BNE mread
    RET

mspecial:
    MOVW extra+24(FP),R1
    MOVM.IA (R1),[R4-R7]
    B msum
mseed:
    MOVW.P 4(R3),R1
    SUB $1,R14
    SUB R1<<4,R0,R1
    MOVM.IA (R1),[R4-R7]
    ADD R8,R4
    ADD R9,R5
    ADD R11,R6
    ADD R12,R7
msum:
    SUB $16,R0,R1
    MOVM.IA (R1),[R8,R9,R11,R12]
    SUB $16,R1
    ADD R4,R8
    ADD R5,R9
    ADD R6,R11
    ADD R7,R12
    MOVM.IA.W [R4-R7],(R0)
    MOVW R2>>7,R2
    SUB.S $5,R2
    BLT mrtail
mreverse:
    MSUB
    MSUB
    MSUB
    MSUB
    SUB.S $4,R2
    BGE mreverse
mrtail:
    ADD.S $4,R2
    BEQ mnext
mback:
    MSUB
    SUB.S $1,R2
    BNE mback
    B mnext
