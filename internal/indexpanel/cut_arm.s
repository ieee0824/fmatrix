//go:build arm.6 && armprobe && cutsprobe && !purego

#include "textflag.h"

// A two-byte or three-byte signed stream. The first byte selects
// a root sum and the sign of the first subtree. R14 is saved by Go.
#define CUTMORE \
    MOVBU.P 1(R1),R5; MOVW R5<<3,R5; WORD $0xe18260d5; \
    WORD $0xe6188f16; WORD $0xe6199f17
#define CUTFIRST \
    MOVBU.P 1(R1),R5; AND $128,R5,R11; ADD R11>>4,R12,R11; \
    MOVM.IA (R11),[R3,R4]; MOVW R5<<3,R5; WORD $0xe18280d5; \
    WORD $0xe6188f13; WORD $0xe6199f14
#define CUTWRITE \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; \
    MOVW R9->16,R9; MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14

TEXT ·cutRowsARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R14
    MOVW width+16(FP),R3
    ADD $2048,R2,R12
    CMP $2,R3
    BLO blocks
    BHI three
two:
    CUTFIRST
    CUTMORE
    CUTWRITE
    BNE two
    RET
three:
    CUTFIRST
    CUTMORE
    CUTMORE
    CUTWRITE
    BNE three
    RET
blocks:
    MOVBU.P 1(R1),R5
    MOVBU 1(R1),R11
    CMP R11,R5
    MOVW R5<<3,R5
    WORD $0xe18280d5
    CUTMORE
    CUTMORE
    // Carry set when first >= last. Sum the 3 terms into K0,
    // otherwise subtract them from K1. SADD16/SSUB16 preserve C.
    MOVW.CS 0(R12),R3
    MOVW.CS 4(R12),R4
    MOVW.CC 8(R12),R3
    MOVW.CC 12(R12),R4
    WORD $0x26188f13
    WORD $0x26199f14
    WORD $0x36138f78
    WORD $0x36149f79
    CUTWRITE
    BNE blocks
    RET
