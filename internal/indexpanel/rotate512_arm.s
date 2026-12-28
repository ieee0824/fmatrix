//go:build arm.6 && armprobe && positionprobe && pairs512probe && !purego

#include "textflag.h"

// R0: current output tile, R11/R1: low/high source cursors, R2: table.
// Short rows keep R12 = 256*(rows remaining-1) + groups remaining.
// Long rows shift that count by 12 and put 8*h+29 into its low bits.
// A register rotation reads R12 modulo 32, independent of either count.
// R14: entry address for the current group of rows with t >= 4.
// R10 is reserved for g. All dynamic control transfers are bounded by
// the group code. The caller supplies validated, internally packed data.
#define LOAD MOVM.IA (R2),[R8,R9]
#define GET WORD $0xe18260d5
#define SUMLO WORD $0xe6188f16
#define SUMHI WORD $0xe6199f17
#define SUM SUMLO; SUMHI
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define POS MOVBU.W -1(R1),R5
#define SAVE ADD R5<<4,R0,R5; MOVM.IA [R6-R9],(R5)
#define NEXTGROUP \
    ADD.S $255,R12; BNE group; ADD $4096,R0; CMP R11,R1; BNE tile; RET
#define SHORTEND(label) PROMOTE; SAVE; SUB.S $256,R12; BPL label; NEXTGROUP
#define READ MOVW.P 4(R11),R4
#define ID0 AND R4<<3,R3,R5
#define ID1 AND R4>>5,R3,R5
#define ID2 AND R4>>13,R3,R5
#define ID3 AND R4>>21,R3,R5

// R5 is ready at every entry. Between each table load and its two
// consumers extract the next offset. At a word boundary, fetch the
// next word and separate its load from the offset using SUMLO.
// The last table load instead hides POS.
#define FULL \
    GET; ID1; SUM; GET; ID2; SUM; GET; ID3; SUM; GET; READ; SUMLO; ID0; SUMHI
#define FOUR FULL; FULL; FULL; FULL
#define SIXTEEN FOUR; FOUR; FOUR; FOUR

TEXT ·pairsRotateARM(SB),NOSPLIT,$4-16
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
    MOVW R12<<12,R12
    ADD R4<<3,R12
    ADD $29,R12
    // R5 will hold the first table address. Keep D4 in R6 until
    // the computed jump has consumed it, before the first GET.
    BIC $3,R4,R6
    ADD R4<<4,R6
    READ
    LOAD
    WORD $0xe0035c74 // AND R5,R3,R4,ROR R12
    WORD $0xe08fe006 // ADD R14,PC,R6. PC points two instructions ahead.
    WORD $0xe1a0f00e // MOV PC,R14
    SIXTEEN; FOUR; FOUR; FOUR; FULL; FULL; FULL
    GET; ID1; SUM; GET; ID2; SUM; GET; ID3; SUM; GET; POS; SUM
    PROMOTE
    SAVE
    SUB.S $0x100000,R12
    MOVW.PL.P 4(R11),R4
    WORD $0x58920300 // LDMPL R2,{R8,R9}. Keep the condition on the instruction.
    WORD $0x50035c74 // ANDPL R5,R3,R4,ROR R12
    WORD $0x51a0f00e // MOVPL PC,R14. Last row never prefetches.
    // Discard the rotation while recovering the group counter.
    ADD $0xff000,R12
    MOVW.S R12>>12,R12
    BNE group
    ADD $4096,R0
    CMP R11,R1
    BNE tile
    RET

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
two:
    LOAD
    POS; MOVW R5<<3,R5; GET; POS; SUM
    MOVW R5<<3,R5; GET; POS; SUM
    SHORTEND(two)
one:
    LOAD
    POS; MOVW R5<<3,R5; GET; POS; SUM
    SHORTEND(one)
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
