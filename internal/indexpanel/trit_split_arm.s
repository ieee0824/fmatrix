//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// Leaf ABI0. R0 destination, R1 ascending halfwords, R2 table,
// R3 descending header bytes, R4 remaining rows. R5 and R12 hold the
// skips. R5 becomes the byte offset. R8/R9 accumulate lanes 02 and 13.
// The four operations of one slot must stay exactly 16 bytes wide.
#define GET MOVHU.P 2(R1),R5; WORD $0xe18260d5
#define PLUS GET; WORD $0xe6188f16; WORD $0xe6199f17
#define MINUS GET; WORD $0xe6188f76; WORD $0xe6199f77
#define TWO(op) op; op
#define FOUR(op) TWO(op); TWO(op)
#define EIGHT(op) FOUR(op); FOUR(op)
#define X16(op) EIGHT(op); EIGHT(op)
#define X32(op) X16(op); X16(op)
#define X64(op) X32(op); X32(op)
#define X128(op) X64(op); X64(op)

TEXT ·tritSplitARM(SB),NOSPLIT,$0-20
    MOVW $dst+0(FP),R5
    MOVM.IA (R5),[R0-R4]
    ADD R1,R3
row:
    MOVBU.W -1(R3),R5
    MOVBU.W -1(R3),R12
    MOVW $0,R8
    MOVW $0,R9
    // Validate both skip bytes before the first selector read. If the
    // first is >128, CMPLS is suppressed and HI remains true.
    CMP $128,R5
    CMP.LS $128,R12
    WORD $0x908ff205 // ADDLS PC,PC,R5,LSL #4
    RET
    X128(PLUS)
    // R12 is still the validated second skip. A32 reads PC at +8.
    WORD $0xe08ff20c // ADD PC,PC,R12,LSL #4
    RET
    X128(MINUS)
    WORD $0xe6bf6078 // SXTH R6,R8
    WORD $0xe6bf7079 // SXTH R7,R9
    MOVW R8->16,R8
    MOVW R9->16,R9
    MOVM.IA.W [R6-R9],(R0)
    SUB.S $1,R4
    BNE row
    RET
