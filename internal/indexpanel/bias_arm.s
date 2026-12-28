//go:build arm.6 && armprobe && arborprobe && biasprobe && !purego

#include "textflag.h"

// Both bodies use the same registers even for the second index. Give
// both functions the same loop offset within a 32-byte line. Padding
// after RET is unreachable. Check the emitted words before timing.
#define OPEN(row, tail) \
    MOVW dst+0(FP),R0; MOVW src+4(FP),R1; MOVW table+8(FP),R2; \
    MOVW bias+12(FP),R3; MOVW m+16(FP),R12; \
row: MOVBU.P 1(R1),R4; MOVM.IA (R3),[R8,R9]; SUB.S $2,R4; BLT tail

#define GET5 WORD $0xe18260d5
#define GET11 WORD $0xe18260db
#define ADDPAIR WORD $0xe6188f16; WORD $0xe6199f17
#define FINISH(done, row) \
    TST $1,R4; BEQ done; MOVBU.P 1(R1),R5; MOVW R5<<3,R5; GET5; ADDPAIR; \
done: WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); SUB.S $1,R12; BNE row; RET; \
    WORD $0; WORD $0; WORD $0; WORD $0

TEXT ·biasControlARM(SB),NOSPLIT,$0-20
    OPEN(cRow,cTail)
cPair:
    MOVBU.P 1(R1),R5
    MOVW R5<<3,R5
    GET5
    ADDPAIR
    MOVBU.P 1(R1),R11
    MOVW R11<<3,R11
    GET11
    ADDPAIR
    SUB.S $2,R4
    BGE cPair
cTail:
    FINISH(cDone,cRow)

TEXT ·biasEarlyARM(SB),NOSPLIT,$0-20
    OPEN(eRow,eTail)
ePair:
    MOVBU.P 1(R1),R5
    MOVBU.P 1(R1),R11
    MOVW R5<<3,R5
    GET5
    MOVW R11<<3,R11
    ADDPAIR
    GET11
    SUB.S $2,R4
    // SADD16 updates GE only. BGE still uses N and V from SUB.S.
    ADDPAIR
    BGE ePair
eTail:
    FINISH(eDone,eRow)
