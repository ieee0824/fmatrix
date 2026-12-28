//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"

// Keep the original serial layout. R11 reads halfwords and R1 moves
// down one header byte per row. R5 holds the current table offset.
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define H1 GET; MOVHU.P 2(R11),R5; SUM
#define H2 H1; H1
#define H4 H2; H2
#define H8 H4; H4
#define H16 H8; H8
#define H32 H16; H16
#define H64 H32; H32
#define PROMOTE \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0)

TEXT ·pairsAhead512ARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R11
    MOVW table+8(FP),R2
    MOVW size+12(FP),R1
    ADD R11,R1
    MOVW $0x80000000,R3
row:
    MOVBU.W -1(R1),R4
    MOVM.IA (R2),[R8,R9]
    // (128-t)<<24 is nonnegative only at t=1..128. At t=0 it
    // has the high bit set but no borrow, unlike t=129..255.
    SUB.S R4<<24,R3,R4
    WORD $0x50db50b2 // LDRHPL R5,[R11],#2
    WORD $0x208ffa24 // ADDCS PC,PC,R4,LSR #20
    RET
    H64; H32; H16; H8; H4; H2; H1
    // No next offset in this row. SADD16 updates GE but preserves C.
    GET
    CMP R1,R11 // C=0 iff low < high
    SUM
    // Empty rows jump here with C=1 and must check the cursors too.
    PROMOTE
    BLO row
    CMP R11,R1
    BNE row
    RET
