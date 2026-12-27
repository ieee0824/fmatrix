//go:build arm.6 && !purego && (!armprobe || cartesianfastprobe)

#include "textflag.h"

// Each parent and child are four full words. R10 is reserved by Go.
#define CARTSPREAD \
    MOVM.IA.W (R1),[R4-R7]; \
    ADD R8,R4; ADD R9,R5; ADD R11,R6; ADD R12,R7; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·cartSpreadARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW delta+8(FP),R2
    MOVW n+12(FP),R3
    MOVM.IA (R2),[R8,R9,R11,R12]
    CMP $4,R3
    BLO sptail
spfour:
    CARTSPREAD
    CARTSPREAD
    CARTSPREAD
    CARTSPREAD
    SUB $4,R3
    CMP $4,R3
    BHS spfour
sptail:
    CMP $0,R3
    BEQ spdone
spone:
    CARTSPREAD
    SUB.S $1,R3
    BNE spone
spdone:
    RET

// R6,R7 hold the outer row. SADD16 R4,R4,R6 and R5,R5,R7.
// SXTH R8,R4 and R11,R5 unpack the low halves. The other two
// lanes are already in the top half, so use an arithmetic shift.
// Each true lane is in [-16384,16256].
#define CARTCROSS \
    MOVM.IA.W (R2),[R4,R5]; \
    WORD $0xe6144f16; WORD $0xe6155f17; \
    WORD $0xe6bf8074; MOVW R4->16,R9; \
    WORD $0xe6bfb075; MOVW R5->16,R12; \
    MOVM.IA.W [R8,R9,R11,R12],(R0)

// The frame saves R14 for use as the outer counter.
TEXT ·cartCrossARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW left+4(FP),R1
    MOVW m+12(FP),R14
crouter:
    MOVM.IA.W (R1),[R6,R7]
    MOVW right+8(FP),R2
    MOVW n+16(FP),R3
    CMP $4,R3
    BLO crtail
crfour:
    CARTCROSS
    CARTCROSS
    CARTCROSS
    CARTCROSS
    SUB $4,R3
    CMP $4,R3
    BHS crfour
crtail:
    CMP $0,R3
    BEQ crdone
crone:
    CARTCROSS
    SUB.S $1,R3
    BNE crone
crdone:
    SUB.S $1,R14
    BNE crouter
    RET
