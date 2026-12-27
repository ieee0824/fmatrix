//go:build arm.6 && !purego && (!armprobe || insideprobe)

#include "textflag.h"

// R8,R9,R11,R12 hold the four sign-extended outer components.
// SXTAH adds the signed low or rotated high half of the input word.
// The add is 32-bit. Register R10 is reserved by Go.
// SXTAH R4,R8,R5 ; SXTAH R6,R11,R7
// SXTAH R5,R9,R5,ROR #16 ; SXTAH R7,R12,R7,ROR #16
#define INSIDECROSS \
    MOVM.IA.W (R2),[R5,R7]; \
    WORD $0xe6b84075; WORD $0xe6bb6077; \
    WORD $0xe6b95875; WORD $0xe6bc7877; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·insideCrossARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW left+4(FP),R1
    MOVW m+12(FP),R14
icouter:
    MOVM.IA.W (R1),[R6,R7]
    WORD $0xe6bf8076
    MOVW R6->16,R9
    WORD $0xe6bfb077
    MOVW R7->16,R12
    MOVW right+8(FP),R2
    MOVW n+16(FP),R3
    SUB.S $4,R3
    BLT ictail
icfour:
    INSIDECROSS
    INSIDECROSS
    INSIDECROSS
    INSIDECROSS
    SUB.S $4,R3
    BGE icfour
ictail:
    ADD.S $4,R3
    BEQ icdone
icone:
    INSIDECROSS
    SUB.S $1,R3
    BNE icone
icdone:
    SUB.S $1,R14
    BNE icouter
    RET
