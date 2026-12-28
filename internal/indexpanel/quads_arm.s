//go:build arm.6 && armprobe && quadsprobe && !purego

#include "textflag.h"

// R11 advances by complete words from the low end, R1 by single
// bytes from the high end. R14 keeps the fixed row origin.
#define OPEN \
    MOVW dst+0(FP),R0; MOVW src+4(FP),R11; MOVW table+8(FP),R2; \
    MOVW bias+12(FP),R14; MOVW size+16(FP),R1; ADD R11,R1; MOVW $2040,R3
#define HEAD(row,n,tail) \
row: MOVBU.W -1(R1),R12; MOVM.IA (R14),[R8,R9]; SUB.S $n,R12; BLT tail

#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define SINGLE MOVBU.W -1(R1),R5; MOVW R5<<3,R5; GET; SUM
#define FINISH(row) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); CMP R11,R1; BNE row; RET
#define A AND R4<<3,R3,R5
#define B0 AND R4>>5,R3,R5
#define C AND R4>>13,R3,R5
#define D AND R4>>21,R3,R5
#define WORDS A; GET; B0; SUM; GET; C; SUM; GET; D; SUM; GET; SUB.S $4,R12
#define REMAIN(loop,out,row) \
    ADD.S $4,R12; BEQ out; \
loop: SINGLE; SUB.S $1,R12; BNE loop; \
out: FINISH(row)

// SUB.S takes R12 into [-4,-1] for every unsigned input byte.
// R12 *= 5, then PC -= R12*4. In A32 PC reads this address + 8.
// The possible targets are PC + 20, 40, 60 and 80 only. The 6
// unreachable words are checked in the final executable, as are
// the three five-instruction suffixes and their shared output.
#define SUFFIX(row) \
    ADD R12<<2,R12; WORD $0xe04ff10c; \
    WORD $0; WORD $0; WORD $0; WORD $0; WORD $0; WORD $0; \
    SINGLE; SINGLE; SINGLE; FINISH(row)

TEXT ·quadsPairARM(SB),NOSPLIT,$4-20
    OPEN
    HEAD(two,2,twoTail)
twoLoop:
    MOVHU.P 2(R11),R4
    A
    GET
    B0
    SUM
    GET
    SUB.S $2,R12
    SUM
    BGE twoLoop
twoTail:
    TST $1,R12
    BEQ twoWrite
    SINGLE
twoWrite:
    FINISH(two)

TEXT ·quadsPlainARM(SB),NOSPLIT,$4-20
    OPEN
    HEAD(plain,4,plainTail)
plainLoop:
    MOVW.P 4(R11),R4
    A
    GET
    SUM
    B0
    GET
    SUM
    C
    GET
    SUM
    D
    GET
    SUM
    SUB.S $4,R12
    BGE plainLoop
plainTail:
    REMAIN(plainRest,plainWrite,plain)
    // Keep all three four-wide bodies at the same offset modulo 32.
    WORD $0; WORD $0; WORD $0; WORD $0; WORD $0; WORD $0

TEXT ·quadsHideARM(SB),NOSPLIT,$4-20
    OPEN
    HEAD(hide,4,hideTail)
hideLoop:
    MOVW.P 4(R11),R4
    WORDS
    // SADD16 writes GE, leaving signed comparison flags intact.
    SUM
    BGE hideLoop
hideTail:
    REMAIN(hideRest,hideWrite,hide)
    // Keep all three four-wide bodies at the same offset modulo 32.
    WORD $0; WORD $0; WORD $0; WORD $0; WORD $0; WORD $0

TEXT ·quadsJumpARM(SB),NOSPLIT,$4-20
    OPEN
    HEAD(jump,4,jumpTail)
jumpLoop:
    MOVW.P 4(R11),R4
    WORDS
    SUM
    BGE jumpLoop
jumpTail:
    SUFFIX(jump)

TEXT ·quadsPrimeARM(SB),NOSPLIT,$4-20
    OPEN
    HEAD(prime,4,primeTail)
    MOVW.P 4(R11),R4
primeLoop:
    WORDS
    MOVW.GE.P 4(R11),R4
    SUM
    BGE primeLoop
primeTail:
    SUFFIX(prime)
