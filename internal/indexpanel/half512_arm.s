//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"

// R11 advances by aligned halfwords. Each is a byte offset, 8..4088.
// Entry 0 holds the common origin. R1 moves backwards from the high
// end. Each unrolled entry must be exactly four A32 instructions.
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define H1 MOVHU.P 2(R11),R5; GET; SUM
#define H2 H1; H1
#define H4 H2; H2
#define H8 H4; H4
#define H16 H8; H8
#define H32 H16; H16
#define H64 H32; H32
#define H128 H64; H64
#define START \
    MOVW dst+0(FP),R0; MOVW src+4(FP),R11; MOVW table+8(FP),R2; \
    MOVW size+12(FP),R1; ADD R11,R1
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define PLACE ADD R4<<4,R0,R4; MOVM.IA [R6-R9],(R4)

// 128-t is nonnegative for every valid length. A32 PC points past
// the early return, at the first halfword load. t=0 skips all selectors.
TEXT ·pairsSerialARM(SB),NOSPLIT,$0-16
    START
row:
    MOVBU.W -1(R1),R4
    MOVM.IA (R2),[R8,R9]
    RSB.S $128,R4,R4
    WORD $0x508ff204 // ADDPL PC,PC,R4,LSL #4
    RET
    H128
    PROMOTE
    MOVM.IA.W [R6-R9],(R0)
    CMP R11,R1
    BNE row
    RET

// R3 counts groups. R12 starts at rows-1, R14 holds a reusable
// entry point. Empty groups expand the origin only once. For other
// groups issue the next halfword load between the LDRD and SADD16.
// The final slot reads a destination byte instead of prefetching.
#undef H1
#define H1 GET; MOVHU.P 2(R11),R5; SUM
TEXT ·pairsHalfARM(SB),NOSPLIT,$4-16
    START
tile:
    MOVBU.W -1(R1),R3
group:
    MOVBU.W -1(R1),R4
    MOVBU.W -1(R1),R12
    MOVM.IA (R2),[R8,R9]
    CMP $0,R4
    BEQ empty
    // The first legal destination is one whole slot after the PC
    // used by ADD. Its preceding slot starts with the error return.
    RSB.S $129,R4,R4
    WORD $0xc0db50b2 // LDRHGT R5,[R11],#2
    WORD $0xe08fe204 // ADD R14,PC,R4,LSL #4
    WORD $0xc1a0f00e // MOVGT PC,R14
    RET
    WORD $0; WORD $0; WORD $0
    H64; H32; H16; H8; H4; H2; H1
    GET
    MOVBU.W -1(R1),R4
    SUM
    PROMOTE
    PLACE
    SUB.S $1,R12
    WORD $0xa8920300 // LDMGEIA R2,{R8,R9}
    WORD $0xa0db50b2 // LDRHGE R5,[R11],#2
    WORD $0xa1a0f00e // MOVGE PC,R14
next:
    SUB.S $1,R3
    BNE group
    ADD $4096,R0
    CMP R11,R1
    BNE tile
    RET
empty:
    PROMOTE
zero:
    MOVBU.W -1(R1),R4
    PLACE
    SUB.S $1,R12
    BGE zero
    B next
