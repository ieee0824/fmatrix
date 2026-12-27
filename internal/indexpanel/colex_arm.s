//go:build arm.6 && !purego && (!armprobe || colexprobe)

#include "textflag.h"

// R6 positive, R5 negative. Byte loads are valid at any alignment.
// R10 is reserved for g. Functions using R14 have a saved link register.
#define COLDELTA \
    MOVBS (R6),R8; MOVBS (R5),R4; SUB R4,R8; \
    MOVBS 1(R6),R9; MOVBS 1(R5),R4; SUB R4,R9; \
    MOVBS 2(R6),R11; MOVBS 2(R5),R4; SUB R4,R11; \
    MOVBS 3(R6),R12; MOVBS 3(R5),R4; SUB R4,R12

TEXT ·colexTableARM(SB),NOSPLIT,$0-16
    MOVW w+0(FP),R0
    MOVW b+4(FP),R1
    MOVW codes+8(FP),R2
    MOVW n+12(FP),R3
ctprep:
    MOVHU.P 2(R2),R4
    AND $31,R4,R5
    ADD R5<<2,R1,R5
    MOVW R4>>5,R6
    ADD R6<<2,R1,R6
    COLDELTA
    MOVM.IA.W [R8,R9,R11,R12],(R0)
    SUB.S $1,R3
    BNE ctprep
    RET

#define COLADD \
    MOVM.IA.W (R1),[R4-R7]; \
    ADD R8,R4; ADD R9,R5; ADD R11,R6; ADD R12,R7; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·colexRunsARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    ADD $16,R0
    MOVW ops+12(FP),R3
    MOVW n+16(FP),R14
crloop:
    MOVM.IA.W (R3),[R1,R2]
    MOVW dst+0(FP),R4
    ADD R1<<4,R4,R1
    MOVW w+8(FP),R4
    CMP $0,R4
    BEQ crinline
    MOVW R2<<22,R5
    ADD R5>>18,R4,R4
    MOVM.IA (R4),[R8,R9,R11,R12]
    B crtype
crinline:
    MOVW b+4(FP),R4
    AND $31,R2,R5
    ADD R5<<2,R4,R5
    MOVW R2>>5,R6
    AND $31,R6
    ADD R6<<2,R4,R6
    COLDELTA
crtype:
    MOVW R2>>10,R2
    MOVW scatter+20(FP),R4
    CMP $0,R4
    BEQ crblock
    MOVW dst+0(FP),R0
    ADD R2<<4,R0,R0
    COLADD
    B crnext
crblock:
    SUB.S $4,R2
    BLT crtail
crfour:
    COLADD
    COLADD
    COLADD
    COLADD
    SUB.S $4,R2
    BGE crfour
crtail:
    ADD.S $4,R2
    BEQ crnext
crone:
    COLADD
    SUB.S $1,R2
    BNE crone
crnext:
    SUB.S $1,R14
    BNE crloop
    RET

// Expand R5 into the two in-order halfword pairs R5,R7.
#define COLHALF \
    WORD $0xe68f6075; WORD $0xe68f7475; \
    WORD $0xe6865817; WORD $0xe6877856

TEXT ·colexExtendARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW b+8(FP),R2
    MOVW n+12(FP),R3
    MOVW (R2),R5
    COLHALF
cextone:
    MOVM.IA.W (R1),[R8,R9]
    WORD $0xe6188f15 // SADD16 R8,R8,R5
    WORD $0xe6199f17 // SADD16 R9,R9,R7
    MOVM.IA.W [R8,R9],(R0)
    SUB.S $1,R3
    BNE cextone
    RET

TEXT ·colexLookupARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW w+4(FP),R1
    MOVW ops+8(FP),R2
    MOVW n+12(FP),R3
clrow:
    MOVW.P 4(R2),R4
    MOVW R4<<16,R5
    ADD R5>>13,R1,R5
    MOVW R4>>16,R4
    ADD R4<<3,R1,R4
    MOVM.IA (R5),[R6,R7]
    MOVM.IA (R4),[R4,R5]
    WORD $0xe6144f16 // SADD16 R4,R4,R6
    WORD $0xe6155f17 // SADD16 R5,R5,R7
    WORD $0xe6bf8074 // SXTH R8,R4
    MOVW R4->16,R9
    WORD $0xe6bfb075 // SXTH R11,R5
    MOVW R5->16,R12
    MOVM.IA.W [R8,R9,R11,R12],(R0)
    SUB.S $1,R3
    BNE clrow
    RET

// Combine a signed high value in four registers with one packed
// low value. SXTAH adds the selected signed halfword to a full word.
#define COLCROSS \
    MOVM.IA.W (R2),[R5,R7]; \
    WORD $0xe6b84075; WORD $0xe6bb6077; \
    WORD $0xe6b95875; WORD $0xe6bc7877; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·colexSplitARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW ops+16(FP),R1
    MOVW n+20(FP),R14
    MOVW $0,R6
    MOVW $0,R7
csloop:
    MOVW.P 4(R1),R3
    MOVW R3>>24,R4
    AND.S $15,R4
    BEQ csout
    MOVW stack+8(FP),R2
    ADD R4<<3,R2,R2
    MOVW R3>>28,R4
    MOVW b+12(FP),R5
    MOVW R4<<2(R5),R5
    COLHALF
    MOVW -8(R2),R6
    MOVW -4(R2),R4
    WORD $0xe6166f15 // SADD16 R6,R6,R5
    WORD $0xe6147f17 // SADD16 R7,R4,R7
    MOVM.IA [R6,R7],(R2)
csout:
    MOVW w+4(FP),R2
    MOVW R3<<19,R4
    ADD R4>>16,R2,R2
    MOVW R3<<8,R3
    MOVW.S R3>>21,R3
    BEQ csnext
    WORD $0xe6bf8076
    MOVW R6->16,R9
    WORD $0xe6bfb077
    MOVW R7->16,R12
    SUB.S $4,R3
    BLT cstail
csfour:
    COLCROSS
    COLCROSS
    COLCROSS
    COLCROSS
    SUB.S $4,R3
    BGE csfour
cstail:
    ADD.S $4,R3
    BEQ csnext
csone:
    COLCROSS
    SUB.S $1,R3
    BNE csone
csnext:
    SUB.S $1,R14
    BNE csloop
    RET
