//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// R0 next output, R1 low cursor, R2 table, R3 high cursor,
// R4 row count, R5 tag or offset. R6:R7 loaded, R8:R9 sums.
// R10 is g, R11 is a temporary pointer. Both functions are leaves.
#define OPEN \
    MOVW $dst+0(FP),R5; MOVM.IA (R5),[R0-R4]; ADD R1,R3
#define TERM \
    MOVHU.P 2(R1),R5; WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17
#define TWO TERM; TERM
#define FOUR TWO; TWO
#define EIGHT FOUR; FOUR
#define H16 EIGHT; EIGHT
#define H32 H16; H16
#define H64 H32; H32
#define H128 H64; H64
// Sign extend the low halves of (0,2) and (1,3) before replacing
// their original registers with the sign extended high halves.
#define PROMOTE \
    WORD $0xe6bf6078; WORD $0xe6bf7079; MOVW R8->16,R8; MOVW R9->16,R9
#define STORE(label) \
    MOVM.IA.W [R6-R9],(R0); SUB.S $1,R4; BNE label; RET

TEXT ·tritHalfARM(SB),NOSPLIT,$0-20
    OPEN
row:
    MOVBU.W -1(R3),R5
    // MOVS R8,R5,LSR #8 always clears R8. C is set for a zero
    // width or an invalid tag. Neither can jump outside the body.
    WORD $0xe1b08425
    MOVW $0,R9
    WORD $0x308ff205 // ADDCC PC,PC,R5,LSL #4
    B empty
    H128
    PROMOTE
    STORE(row)
empty:
    MOVW $0,R6
    MOVW $0,R7
    STORE(row)

TEXT ·tritRefARM(SB),NOSPLIT,$0-20
    OPEN
row:
    MOVBU.W -1(R3),R5
    CMP $128,R5
    BHI parent
    MOVW $0,R8
    MOVW $0,R9
jump:
    WORD $0xe08ff205 // ADD PC,PC,R5,LSL #4
    WORD $0          // PC reads the address of the first slot.
    H128
    PROMOTE
    STORE(row)
parent:
    SUB $127,R5 // 255-t -> 128-t in 2..128
    MOVBU.W -1(R3),R11
    SUB R11<<4,R0,R11
    // Decrement before: the first word is at dst - 16*(d+1).
    MOVM.DB (R11),[R6-R9]
    WORD $0xe6868818 // PKHBT R8,R6,R8,LSL #16
    WORD $0xe6879819 // PKHBT R9,R7,R9,LSL #16
    B jump
