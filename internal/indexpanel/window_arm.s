//go:build arm.6 && armprobe && windowprobe && !purego

#include "textflag.h"

// Two windows at once. Each pair is laid out in two halfword lanes
// per register, ordered (0,2) and (1,3) as in bandFill.
#define PLUS \
    MOVM.IA.W (R2),[R6,R7]; WORD $0xe6144f16; WORD $0xe6155f17; \
    MOVM.IA.W (R2),[R6,R7]; WORD $0xe6188f16; WORD $0xe6199f17
#define SAVE MOVM.IA.W [R4,R5,R8,R9],(R0)
#define SHIFT \
    MOVM.IA.W (R1),[R6,R7]; WORD $0xe6144f76; WORD $0xe6155f77; \
    MOVM.IA.W (R1),[R6,R7]; WORD $0xe6188f76; WORD $0xe6199f77; PLUS; SAVE

TEXT ·winSums(SB),NOSPLIT,$0-8
    MOVW out+0(FP),R0
    MOVW pairs+4(FP),R1
    MOVW R1,R2
    MOVW R1,R3
    MOVW $0,R4
    MOVW $0,R5
    MOVW $0,R8
    MOVW $0,R9
    MOVW $12,R12
first:
    PLUS
    SUB.S $1,R12
    BNE first
    SAVE
    MOVW $52,R12
advance:
    SHIFT
    SUB.S $1,R12
    BNE advance
    MOVW R3,R2
    MOVW $11,R12
wrap:
    SHIFT
    SUB.S $1,R12
    BNE wrap
    RET

// R8,R9 contain the window at R11+R5. R6,R7 read the next hole
// sum at R3+R5. SSUB16 subtracts both signed halfwords independently.
#define WINDOW \
    AND $127,R4,R5; MOVW R5<<3,R5; WORD $0xe18b80d5
#define MINUS \
    WORD $0xe18360d5; WORD $0xe6188f76; WORD $0xe6199f77
#define OUTPUT \
    WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
    MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14
#define RANKS \
    WINDOW; MOVW $0x3ff8,R6; AND R4>>4,R6,R5; MINUS; \
    AND R4>>15,R12,R5; MINUS; MOVW R4>>28,R5; ORR R1<<4,R5; \
    AND R5<<3,R12,R5; MINUS; MOVW R1>>6,R5; MOVW R5<<3,R5; MINUS; OUTPUT
#define HOLES \
    CLZ R4,R1; BIC R12>>R1,R4; CLZ R4,R6; BIC R12>>R6,R4; \
    SUB R1,R6,R6; ADD R1,R4,R5; AND $127,R5; ADD R6<<7,R5; MOVW R5<<3,R5; MINUS

TEXT ·winRows(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW codes+4(FP),R2
    MOVW table+8(FP),R3
    MOVW rows+12(FP),R14
    MOVW stride+16(FP),R4
    MOVW $0x1ff8,R12
    ADD $15360,R3,R11
    CMP $3,R4
    BLT mask
    BGT padded
six:
    MOVHU.P 2(R2),R4
    MOVHU.P 2(R2),R6
    ORR R6<<16,R4
    MOVHU.P 2(R2),R1
    RANKS
    BNE six
    RET
padded:
    MOVW.P 4(R2),R4
    MOVHU.P 4(R2),R1
    RANKS
    BNE padded
    RET
mask:
    MOVW $0x80000000,R12
    SUB $1024,R3
four:
    MOVW.P 4(R2),R4
    WINDOW
    HOLES
    HOLES
    HOLES
    HOLES
    OUTPUT
    BNE four
    RET
