//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"
#include "join512_arm.h"

// R11 consumes aligned words. R1 visits the headers and relative row
// numbers in reverse address order. The lower byte of R12 holds the
// remaining group count, even while its upper bits count down rows.
// At a group's end this is g-256. Adding 255 recovers g-1.
#define BIAS MOVM.IA (R2),[R8,R9]
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define LOW AND R4<<3,R3,R5
#define MID AND R4>>6,R3,R5
#define HIGH AND R4>>15,R3,R5
#define READ MOVW.P 4(R11),R4
#define POS MOVBU.W -1(R1),R5
#define OFFSET ADD R5<<4,R0,R5
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define WRITE MOVM.IA [R6-R9],(R5)
#define MORE ADD.S $255,R12; BNE group; ADD $4096,R0; CMP R11,R1; BNE tile; RET

// Before the last word the three entries must be four instructions
// apart. Interleave the next word load with the final accumulation.
#define TRI LOW; GET; SUM; MID; GET; SUM; HIGH; GET; READ; SUM
#define TRI2 TRI; TRI
#define TRI8 TRI2; TRI2; TRI2; TRI2
#define TRI42 TRI8; TRI8; TRI8; TRI8; TRI8; TRI2

// h=4*(42-(t-1)/3)+2-(t-1)%3. For t>=3 reject h=0 and residue 3.
// Each set of three terms is 52 bytes, each skipped first slot 16.
// AND R4,#3 followed by a conditional compare checks both invalid cases.
// The first PC-relative add points two words beyond itself. No pool or
// alignment holes are allowed in the suffix. Check the linked A32 words.
#define TRI_START \
    MOVW dst+0(FP),R0; MOVW src+4(FP),R11; MOVW table+8(FP),R2; \
    MOVW size+12(FP),R1; ADD R11,R1; \
    MOVW $512,R3; SUB $1,R3; MOVW R3<<3,R3; \
tile: MOVBU.W -1(R1),R12; \
group: MOVBU.W -1(R1),R4; MOVBU.W -1(R1),R5; ORR R5<<8,R12; \
    CMP $169,R4; BHS short; \
    AND $3,R4,R6; CMP $0,R4; CMP.NE $3,R6; BEQ badClass; \
    BIC $3,R4,R5; ADD R5<<1,R5,R7; ADD R7<<2,R5; ADD R6<<4,R5; \
    BIAS; READ; WORD $0xe08fe005; WORD $0xe1a0f00e; \
    TRI42; \
    LOW; GET; MID; SUM; GET; HIGH; SUM; GET; POS; SUM; \
    PROMOTE; OFFSET; WRITE; SUB.S $256,R12; \
    WORD $0x58920300; MOVW.PL.P 4(R11),R4; WORD $0x51a0f00e; \
    MORE; \
short: CMP $171,R4; BHI special; BEQ zero; CMP $170,R4; BEQ one

#define BYTE_POS AND $255,R4,R5; OFFSET
#define TOP_POS ADD R4>>20,R0,R5
#define TRI_OLD \
two: BIAS; READ; MID; GET; HIGH; SUM; GET; BYTE_POS; SUM; PROMOTE; WRITE; \
    SUB.S $256,R12; BPL two; MORE; \
one: BIAS; READ; HIGH; GET; BYTE_POS; SUM; PROMOTE; WRITE; SUB.S $256,R12; BPL one; MORE
#define TRI_TOP \
two: BIAS; READ; LOW; GET; MID; SUM; GET; TOP_POS; SUM; PROMOTE; WRITE; \
    SUB.S $256,R12; BPL two; MORE; \
one: BIAS; READ; MID; GET; TOP_POS; SUM; PROMOTE; WRITE; SUB.S $256,R12; BPL one; MORE
#define TRI_ZERO \
zero: BIAS; PROMOTE; \
zeroRow: POS; OFFSET; WRITE; SUB.S $256,R12; BPL zeroRow; \
nextGroup: MORE; \
badClass: RET

TEXT ·pairsTripleARM(SB),NOSPLIT,$4-16
    TRI_START
    TRI_OLD
    TRI_ZERO
special:
    RET

TEXT ·pairsTopARM(SB),NOSPLIT,$4-16
    TRI_START
    TRI_TOP
    TRI_ZERO
special:
    RET

TEXT ·pairsJoinARM(SB),NOSPLIT,$4-16
    TRI_START
    TRI_TOP
    TRI_ZERO
special:
    JOIN512

TEXT ·pairsSaveARM(SB),NOSPLIT,$4-16
    TRI_START
    TRI_TOP
    TRI_ZERO
special:
    SAVE512
