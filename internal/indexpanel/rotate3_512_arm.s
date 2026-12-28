//go:build arm.6 && armprobe && positionprobe && pairs512probe && !purego

#include "textflag.h"

// The PairsTop format has 9-bit IDs. For t>=3, q = h & 3 is the
// first slot in a word. The low bits of R12 carry 29+9*q, giving
// the shift that selects bits 9*q..9*q+8 into table offset bits 3..11.
#define BIAS MOVM.IA (R2),[R8,R9]
#define GET WORD $0xe18260d5
#define SUMLO WORD $0xe6188f16
#define SUMHI WORD $0xe6199f17
#define SUM SUMLO; SUMHI
#define LOW AND R4<<3,R3,R5
#define MID AND R4>>6,R3,R5
#define HIGH AND R4>>15,R3,R5
#define READ MOVW.P 4(R11),R4
#define POS MOVBU.W -1(R1),R5
#define OFFSET ADD R5<<4,R0,R5
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define WRITE MOVM.IA [R6-R9],(R5)
#define MORE ADD.S $255,R12; BNE group; ADD $4096,R0; CMP R11,R1; BNE tile; RET
#define TOP_POS ADD R4>>20,R0,R5

// All legal computed entries start at a GET. At a word boundary the
// independent SUMLO separates the next word load and offset extraction.
#define TRI GET; MID; SUM; GET; HIGH; SUM; GET; READ; SUMLO; LOW; SUMHI
#define TRI2 TRI; TRI
#define TRI8 TRI2; TRI2; TRI2; TRI2
#define TRI42 TRI8; TRI8; TRI8; TRI8; TRI8; TRI2

TEXT ·pairsRotate3ARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R11
    MOVW table+8(FP),R2
    MOVW size+12(FP),R1
    ADD R11,R1
    MOVW $512,R3
    SUB $1,R3
    MOVW R3<<3,R3
tile:
    MOVBU.W -1(R1),R12
group:
    MOVBU.W -1(R1),R4
    MOVBU.W -1(R1),R5
    ORR R5<<8,R12
    CMP $169,R4
    BHS short
    // Refuse width 129 and unused entries before touching a word.
    AND $3,R4,R6
    CMP $0,R4
    CMP.NE $3,R6
    BEQ badClass
    BIC $3,R4,R5
    ADD R5<<1,R5,R7
    ADD R7<<2,R5
    ADD R6<<4,R5,R7
    // R7 is D3. Pack both counters above the rotation field.
    ADD R6<<3,R6
    ADD R12<<12,R6,R12
    ADD $29,R12
    READ
    BIAS
    WORD $0xe0035c74 // AND R5,R3,R4,ROR R12
    WORD $0xe08fe007 // ADD R14,PC,R7
    WORD $0xe1a0f00e // MOV PC,R14
    TRI42
    GET; MID; SUM; GET; HIGH; SUM; GET; POS; SUM
    PROMOTE
    OFFSET
    WRITE
    SUB.S $0x100000,R12
    MOVW.PL.P 4(R11),R4
    WORD $0x58920300 // LDMPL R2,{R8,R9}
    WORD $0x50035c74 // ANDPL R5,R3,R4,ROR R12
    WORD $0x51a0f00e // MOVPL PC,R14
    ADD $0xff000,R12
    MOVW.S R12>>12,R12
    BNE group
    ADD $4096,R0
    CMP R11,R1
    BNE tile
    RET
short:
    CMP $171,R4
    BHI badClass
    BEQ zero
    CMP $170,R4
    BEQ one
two:
    BIAS; READ; LOW; GET; MID; SUM; GET; TOP_POS; SUM; PROMOTE; WRITE
    SUB.S $256,R12; BPL two; MORE
one:
    BIAS; READ; MID; GET; TOP_POS; SUM; PROMOTE; WRITE
    SUB.S $256,R12; BPL one; MORE
zero:
    BIAS
    PROMOTE
zeroRow:
    POS
    OFFSET
    WRITE
    SUB.S $256,R12
    BPL zeroRow
    MORE
badClass:
    RET
