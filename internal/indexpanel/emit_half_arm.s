//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"

// R0 destination, R1 low cursor, R2 8-byte table, R3 high cursor,
// R4 remaining groups, R5 width then offset then output position.
// R11 holds the group's entry point. R12 counts rows from n-1.
// R10 is g. R14 keeps the caller's link throughout this leaf.
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define H1 GET; MOVHU.P 2(R1),R5; SUM
#define H2 H1; H1
#define H4 H2; H2
#define H8 H4; H4
#define H16 H8; H8
#define H32 H16; H16
#define H64 H32; H32
#define POS MOVHU.W -2(R3),R5
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define PLACE ADD R5<<4,R0,R5; MOVM.IA [R6-R9],(R5)

TEXT ·emitHalfARM(SB),NOSPLIT,$0-28
    MOVW $dst+0(FP),R5
    MOVM.IA (R5),[R0-R4]
    ADD R1,R3
group:
    MOVBU.W -1(R3),R5
    MOVBU.W -1(R3),R12
    MOVM.IA (R2),[R8,R9]
    CMP $0,R5
    BEQ empty
    // For 1..128, PC at ADD points to MOVGT. Skip the latter and
    // three error instructions, then 128-t four-instruction slots.
    RSB.S $129,R5,R5
    WORD $0xe08fb205 // ADD R11,PC,R5,LSL #4
    WORD $0xc0d150b2 // LDRHGT R5,[R1],#2
    WORD $0xc1a0f00b // MOVGT PC,R11
    MOVW $0,R1
    MOVW R1,R2
    B result
    H64; H32; H16; H8; H4; H2; H1
    GET
    POS
    SUM
    PROMOTE
    PLACE
    SUB.S $1,R12
    WORD $0xa8920300 // LDMGEIA R2,{R8,R9}
    WORD $0xa0d150b2 // LDRHGE R5,[R1],#2
    WORD $0xa1a0f00b // MOVGE PC,R11
next:
    SUB.S $1,R4
    BNE group
    MOVW src+4(FP),R0
    MOVW size+12(FP),R2
    SUB R0,R1
    ADD R0,R2
    SUB R3,R2
result:
    MOVW R1,lo+20(FP)
    MOVW R2,hi+24(FP)
    RET
empty:
    PROMOTE
zero:
    POS
    PLACE
    SUB.S $1,R12
    BGE zero
    B next
