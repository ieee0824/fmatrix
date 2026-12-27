//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && !purego

#include "textflag.h"

// A dictionary entry is the sum of width pairs of 4-bit table words.
// R12..R12+256*width is the seed arena. R4 is its exclusive end.
TEXT ·wideJoinARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW masks+4(FP),R1
    MOVW tmp+8(FP),R12
    MOVW q+12(FP),R3
    MOVW width+16(FP),R4
    ADD R4<<8,R12,R4
wideWord:
    MOVW R12,R2
    MOVW $0,R8
    MOVW $0,R9
wideByte:
    MOVBU.P 1(R1),R11
    AND $15,R11,R5
    MOVW R5<<3,R5
    WORD $0xe18260d5 // LDRD R6,R7,[R2,R5]
    AND $240,R11,R5
    WORD $0xe6188f16 // SADD16 R8,R8,R6
    WORD $0xe6199f17 // SADD16 R9,R9,R7
    MOVW R5>>1,R5
    ADD $128,R5
    WORD $0xe18260d5
    ADD $256,R2
    WORD $0xe6188f16
    WORD $0xe6199f17
    CMP R4,R2
    BNE wideByte
    MOVM.IA.W [R8,R9],(R0)
    SUB.S $1,R3
    BNE wideWord
    RET
