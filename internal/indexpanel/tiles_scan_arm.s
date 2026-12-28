//go:build arm.6 && armprobe && tilesprobe && biasprobe && !purego

#include "textflag.h"

// Head advances by one count byte and, for paired streams, one byte
// on an odd row. The tail is always halfword-aligned. Compare pointers
// after the row, so empty rows before the last one remain observable.
#define SETUP \
    MOVW dst+0(FP),R0; MOVW head+4(FP),R1; MOVW w+8(FP),R2; \
    MOVW size+12(FP),R12; ADD R1,R12
#define BEGIN(row,tail) \
row: MOVBU.P 1(R1),R3; MOVM.IA (R2),[R8,R9]; SUB.S $2,R3; BLT tail

#define WRITE(row) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); CMP R1,R12; BNE row; RET

#define ADDSIX WORD $0xe6188f16; WORD $0xe6199f17
#define ADDFOUR WORD $0xe6188f14; WORD $0xe6199f15
#define GETONE WORD $0xe18260d4
#define GETTWO GETONE; WORD $0xe18240db
#define IDS AND R11<<3,R14,R4; AND R11>>5,R14,R11
#define LAST(join,row) \
    TST $1,R3; BEQ join; MOVBU.P 1(R1),R4; MOVW R4<<3,R4; GETONE; ADDSIX; \
join: WRITE(row)

TEXT ·tilesPairedARM(SB),NOSPLIT,$4-16
    SETUP
    MOVW $0x7f8,R14
    BEGIN(pRow,pTail)
pLoop:
    MOVHU.W -2(R12),R11
    SUB.S $2,R3
    IDS
    GETTWO
    ADDSIX
    ADDFOUR
    BGE pLoop
pTail:
    LAST(pJoin,pRow)

TEXT ·tilesAheadARM(SB),NOSPLIT,$4-16
    SETUP
    MOVW $0x7f8,R14
    BEGIN(aRow,aTail)
    MOVHU.W -2(R12),R11
aLoop:
    IDS
    GETTWO
    SUB.S $2,R3
    // SADD16 only updates GE, not N and V. The final halfword must
    // not be fetched when there are fewer than two items left.
    MOVHU.GE.W -2(R12),R11
    ADDSIX
    ADDFOUR
    BGE aLoop
aTail:
    LAST(aJoin,aRow)

TEXT ·tilesOffsetsARM(SB),NOSPLIT,$0-16
    SETUP
    BEGIN(oRow,oTail)
oLoop:
    MOVHU.W -2(R12),R4
    MOVHU.W -2(R12),R11
    SUB.S $2,R3
    GETTWO
    ADDSIX
    ADDFOUR
    BGE oLoop
oTail:
    TST $1,R3
    BEQ oJoin
    MOVHU.W -2(R12),R4
    GETONE
    ADDSIX
oJoin:
    WRITE(oRow)
