//go:build arm.6 && armprobe && turnsprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"

// 4 banks of 128 entries. The selector high bit chooses a prefix.
// The XOR of the earlier high bits chooses the negative half.
TEXT ·turnTableARM(SB),NOSPLIT,$4-8
    MOVW w+0(FP),R0
    MOVW b+4(FP),R2
    ADD $1024,R0,R1
    ADD $2048,R0,R3
    ADD $3072,R0,R11
    MOVW $0,R8
    MOVW $0,R9
    MOVW $0,R12
    MOVW $128,R14
table:
    MOVW.P 4(R2),R5
    SHELFHALF
    MOVM.IA.W [R5,R7],(R0)
    WORD $0xe6188f15
    WORD $0xe6199f17
    MOVM.IA.W [R8,R9],(R1)
    WORD $0xe61c4f75
    WORD $0xe61c6f77
    MOVM.IA.W [R4,R6],(R3)
    WORD $0xe61c4f78
    WORD $0xe61c6f79
    MOVM.IA.W [R4,R6],(R11)
    SUB.S $1,R14
    BNE table
    RET

#define ZERO MOVW $0,R8; MOVW $0,R9
#define OUTPUT \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0)
#define PLUS WORD $0xe6188f16; WORD $0xe6199f17
#define LOOKUP MOVBU.P 1(R1),R5; AND $128,R11,R12; EOR R5,R11; \
    ORR R12<<1,R5; MOVW R5<<3,R5; WORD $0xe18260d5; PLUS

TEXT ·turnOrderARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW w+8(FP),R2
    MOVW m+12(FP),R3
orderRow:
    MOVBU.P 1(R1),R4
    MOVW $0,R11
    ZERO
    SUB.S $2,R4
    BLT orderTail
orderPair:
    LOOKUP
    LOOKUP
    SUB.S $2,R4
    BGE orderPair
orderTail:
    TST $1,R4
    BEQ orderDone
    LOOKUP
orderDone:
    OUTPUT
    SUB.S $1,R3
    BNE orderRow
    RET

// Same row bodies for the always-plain and per-row orientation experiments.
#define INDEX MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define EVEN INDEX; WORD $0xe18260d5; PLUS
#define ODD INDEX; WORD $0xe18360d5; PLUS

TEXT ·turnFlipARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW even+8(FP),R2
    MOVW odd+12(FP),R3
    MOVW m+16(FP),R12
flipRow:
    MOVBU.P 1(R1),R4
    AND $128,R4,R11
    BIC $128,R4
    ZERO
    SUB.S $2,R4
    BLT flipTail
flipPair:
    EVEN
    ODD
    SUB.S $2,R4
    BGE flipPair
flipTail:
    TST $1,R4
    BEQ flipDone
    EVEN
flipDone:
    CMP $0,R11
    BEQ emit
    MOVW $2032,R5
    WORD $0xe18260d5
    WORD $0xe6168f78
    WORD $0xe6179f79
emit:
    OUTPUT
    SUB.S $1,R12
    BNE flipRow
    RET
