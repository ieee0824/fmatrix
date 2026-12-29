//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && !purego

#include "textflag.h"

// z is a stream of byte pairs, even at odd addresses. Decode a
// right-hand row in natural lane order, all subtractions are per halfword.
// Addresses may repeat (even in consecutive events).
TEXT ·mendSubtractARM(SB),NOSPLIT,$0-16
    MOVW w+0(FP),R0
    MOVW b+4(FP),R1
    MOVW z+8(FP),R2
    MOVW count+12(FP),R3
downNext:
    MOVBU.P 1(R2),R4
    MOVBU.P 1(R2),R5
    ADD R4<<3,R0,R4
    MOVW (R1)(R5<<2),R5
    MOVM.IA (R4),[R6,R7]
    WORD $0xe68f8075 // SXTB16 R8,R5
    WORD $0xe68f9475 // SXTB16 R9,R5,ROR #8
    WORD $0xe688b819 // PKHBT R11,R8,R9,LSL #16
    WORD $0xe689c858 // PKHTB R12,R9,R8,ASR #16
    WORD $0xe6166f7b // SSUB16 R6,R6,R11
    WORD $0xe6177f7c // SSUB16 R7,R7,R12
    MOVM.IA [R6,R7],(R4)
    SUB.S $1,R3
    BNE downNext
    RET
