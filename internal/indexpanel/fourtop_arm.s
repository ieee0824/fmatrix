//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"

// R0: current output tile, R11/R1: low/high source cursors, R2: table.
// R12 = 256*(rows remaining-1) + groups remaining (including this one).
// R14: entry address for the current group of rows with t >= 4.
// R10 is reserved for g. All dynamic control transfers are bounded by
// the group code. The caller supplies validated, internally packed data.
#define LOAD MOVM.IA (R2),[R8,R9]
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define POS MOVBU.W -1(R1),R5
#define SAVE ADD R5<<4,R0,R5; MOVM.IA [R6-R9],(R5)
#define NEXTGROUP \
    ADD.S $255,R12; BNE group; ADD $4096,R0; CMP R11,R1; BNE tile; RET
#define SHORTEND(label) PROMOTE; SAVE; SUB.S $256,R12; BPL label; NEXTGROUP
#define TOPEND(label) \
    PROMOTE; MOVM.IA [R6-R9],(R5); SUB.S $256,R12; BPL label; NEXTGROUP
#define TOP ADD R4>>20,R0,R5
#define MID AND R4>>6,R3,R5
#define READ MOVW.P 4(R11),R4
#define ID0 AND R4<<3,R3,R5
#define ID1 AND R4>>5,R3,R5
#define ID2 AND R4>>13,R3,R5
#define ID3 AND R4>>21,R3,R5

// Before the last word all four offsets must be valid entry points.
// Reading the next word between the last GET and SUM preserves that
// property. The last word is entered only at ID0, allowing lookahead
// after every GET. The three-item case has a separate entry below.
#define FULL \
    ID0; GET; SUM; ID1; GET; SUM; ID2; GET; SUM; ID3; GET; READ; SUM
#define FOUR FULL; FULL; FULL; FULL
#define SIXTEEN FOUR; FOUR; FOUR; FOUR

TEXT ·pairsFourTopARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R11
    MOVW table+8(FP),R2
    MOVW size+12(FP),R1
    ADD R11,R1
    MOVW $255,R3
    MOVW R3<<3,R3
tile:
    MOVBU.W -1(R1),R12
group:
    MOVBU.W -1(R1),R4
    MOVBU.W -1(R1),R5
    ORR R5<<8,R12
    CMP $125,R4
    BHS short
    // h = 128-t in 0..124. Byte displacement 16*h+(h&~3).
    BIC $3,R4,R5
    ADD R4<<4,R5
    LOAD
    READ
    WORD $0xe08fe005 // ADD R14,PC,R5. PC points two instructions ahead.
    WORD $0xe1a0f00e // MOV PC,R14
    SIXTEEN; FOUR; FOUR; FOUR; FULL; FULL; FULL
    ID0; GET; ID1; SUM; GET; ID2; SUM; GET; ID3; SUM; GET; POS; SUM
    PROMOTE
    SAVE
    SUB.S $256,R12
    WORD $0x58920300 // LDMPL R2,{R8,R9}. Keep the condition on the instruction.
    MOVW.PL.P 4(R11),R4
    WORD $0x51a0f00e // MOVPL PC,R14. Last row never prefetches.
    NEXTGROUP

short:
    CMP $128,R4
    BHS zero
    SUB $125,R4
    WORD $0xe08ff104 // ADD PC,PC,R4,LSL #2. Only 0, 1, 2 are reachable.
    WORD $0
    B three
    B two
    B one

three:
    LOAD
    READ
    ID1; GET; ID2; SUM; GET; ID3; SUM; GET; AND $255,R4,R5; SUM
    SHORTEND(three)
// Width 1 and 2 use the P3 Top layout with 8-bit table IDs.
// Bits 18..23 are zero. The position byte can be used as pos*16
// without a separate mask. All other paths keep the original P4 format.
two:
    LOAD
    READ
    ID0; GET; MID; SUM; GET; TOP; SUM
    TOPEND(two)
one:
    LOAD
    READ
    MID; GET; TOP; SUM
    TOPEND(one)
zero:
    // CMP in short is still live. Reject 129..255 without using a
    // variable PC or touching a table or output entry.
    BHI invalid
    LOAD
    PROMOTE
writezero:
    POS
    SAVE
    SUB.S $256,R12
    BPL writezero
    NEXTGROUP
invalid:
    RET
