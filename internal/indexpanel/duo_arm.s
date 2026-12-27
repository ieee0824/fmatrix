//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && !purego

#include "textflag.h"

// R0 advances through output. R1 advances through interleaved byte IDs.
// Base registers are R2, R3, and for four tables R11, R14. All table
// entries are 8-byte aligned. Even 128 terms of -128 fit a halfword.
// Keep each matched pair's instruction multiset and load/store order.
// MOVW, AND, SXTH, SADD16 and STMIA preserve the loop's NZCV flags.
#define LO MOVBU.P 1(R1),R4
#define HI MOVBU.P 1(R1),R5
#define SHL MOVW R4<<3,R4
#define SHH MOVW R5<<3,R5
#define FIRST WORD $0xe18280d4
#define SECOND WORD $0xe18360d5
#define THIRD WORD $0xe18b60d4
#define FOURTH WORD $0xe18e60d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define STORE \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0)

TEXT ·duoTwoARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW pitchB+16(FP),R3
    MOVW m+12(FP),R12
    MOVW mode+20(FP),R4
    ADD R2,R3
    CMP $1,R4
    BEQ serial2
    CMP $4,R4
    BLT issue2
    MOVW $0x7f8,R11
    MOVW.S R12>>1,R12
    BEQ tail2
    CMP $4,R4
    BEQ word2
    B early2

serial2:
    LO; SHL; HI; SHH
    FIRST; SECOND
    SUM
    STORE
    SUB.S $1,R12
    BNE serial2
    RET

issue2:
    LO; HI; SHL; SHH
    FIRST; SECOND
    SUB.S $1,R12
    SUM
    STORE
    BNE issue2
    RET

// Four unsigned IDs from one aligned little-endian word, scaled by 8.
// Both variants read exactly two rows and never look beyond the input.
#define P0 AND R14<<3,R11,R4
#define P1 AND R14>>5,R11,R5
#define P2 AND R14>>13,R11,R4
#define P3 AND R14>>21,R11,R5
word2:
    MOVW.P 4(R1),R14
    P0; FIRST; P1; SECOND
    SUM
    STORE
    P2; FIRST; P3; SECOND
    SUM
    STORE
    SUB.S $1,R12
    BNE word2
    B tail2

early2:
    MOVW.P 4(R1),R14
    P0; P1; FIRST; SECOND
    P2; P3
    SUM
    STORE
    FIRST; SECOND
    SUB.S $1,R12
    SUM
    STORE
    BNE early2
    B tail2

tail2:
    MOVW m+12(FP),R12
    AND.S $1,R12
    BNE issue2
    RET

TEXT ·duoFourARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW pitchB+16(FP),R5
    MOVW m+12(FP),R12
    MOVW mode+20(FP),R4
    ADD R2,R5,R3
    ADD R3,R5,R11
    ADD R11,R5,R14
    CMP $1,R4
    BEQ serial4
    CMP $4,R4
    BLT issue4
    // The four bases, 0x7f8 mask and code word leave no register for
    // the iteration limit. Charge both word variants the same stack load.
    ADD R12<<2,R1,R5
    MOVW R5,limit-4(SP)
    MOVW $0x7f8,R12
    CMP $4,R4
    BEQ word4
    B early4

serial4:
    LO; SHL; HI; SHH
    FIRST; SECOND
    SUM
    LO; SHL; HI; SHH
    THIRD
    SUM
    FOURTH
    SUM
    STORE
    SUB.S $1,R12
    BNE serial4
    RET

issue4:
    LO; HI; SHL; SHH
    FIRST; SECOND
    LO; HI
    SUM
    SHL; SHH
    THIRD
    SUB.S $1,R12
    SUM
    FOURTH
    SUM
    STORE
    BNE issue4
    RET

// R6 serves as the first offset before the second lookup overwrites it.
// Each load uses an offset register distinct from both destinations.
#define Q0 AND R4<<3,R12,R6
#define Q1 AND R4>>5,R12,R5
#define Q2 AND R4>>13,R12,R5
#define Q3 AND R4>>21,R12,R4
#define START4 WORD $0xe18280d6
#define NEXT4 WORD $0xe18b60d5
#define LAST4 WORD $0xe18e60d4

word4:
    MOVW.P 4(R1),R4
    Q0; START4
    Q1; SECOND
    SUM
    Q2; NEXT4
    SUM
    Q3; LAST4
    SUM
    MOVW limit-4(SP),R5
    STORE
    CMP R5,R1
    BNE word4
    RET

early4:
    MOVW.P 4(R1),R4
    Q0; Q1; START4; SECOND
    Q2; Q3
    SUM
    NEXT4
    SUM
    LAST4
    MOVW limit-4(SP),R5
    SUM
    STORE
    CMP R5,R1
    BNE early4
    RET
