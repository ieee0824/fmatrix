//go:build arm.6 && !purego && (!armprobe || radixprobe)

#include "textflag.h"

// Aligned RHS loads. TST is the only flag-setting instruction until
// the count decrement. SXTB16 twice, then PKHBT and PKHTB restore the
// four in-order halfwords before conditional signed additions.
TEXT ·radixLinesARM(SB),NOSPLIT,$4-28
    MOVW w+0(FP),R0
    MOVW b+4(FP),R1
    MOVW data+8(FP),R2
    MOVW n+20(FP),R14
rlstart:
    MOVW base_lo+12(FP),R8
    MOVW base_hi+16(FP),R9
    MOVBU.P 1(R2),R3
    CMP $0,R3
    BEQ rlout
rlin:
    MOVBU.P 1(R2),R4
    AND $127,R4,R5
    MOVW R5<<2(R1),R5
    TST $128,R4
    WORD $0xe68f6075 // SXTB16 R6,R5
    WORD $0xe68f7475 // SXTB16 R7,R5,ROR #8
    WORD $0xe6865817 // PKHBT R5,R6,R7,LSL #16
    WORD $0xe6877856 // PKHTB R7,R7,R6,ASR #16
    WORD $0x06188f15 // SADD16EQ R8,R8,R5
    WORD $0x06199f17 // SADD16EQ R9,R9,R7
    WORD $0x16188f75 // SSUB16NE R8,R8,R5
    WORD $0x16199f77 // SSUB16NE R9,R9,R7
    SUB.S $1,R3
    BNE rlin
rlout:
    MOVM.IA.W [R8,R9],(R0)
    SUB.S $1,R14
    BNE rlstart
    MOVW data+8(FP),R3
    SUB R3,R2,R2
    MOVW R2,ret+24(FP)
    RET

// The correction stream is byte-aligned. The RHS can also be unaligned.
TEXT ·radixPatchARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW b+4(FP),R1
    MOVW data+8(FP),R2
    MOVW n+12(FP),R14
rpfix:
    MOVBU.P 1(R2),R3
    MOVBU.P 1(R2),R4
    ORR R4<<8,R3,R3
    ADD R3<<4,R0,R3
    MOVBU.P 1(R2),R4
    AND $127,R4,R5
    ADD R5<<2,R1,R5
    MOVM.IA (R3),[R6,R7,R8,R9]
    TST $128,R4
    MOVBS 0(R5),R4
    ADD.EQ R4,R6
    SUB.NE R4,R6
    MOVBS 1(R5),R4
    ADD.EQ R4,R7
    SUB.NE R4,R7
    MOVBS 2(R5),R4
    ADD.EQ R4,R8
    SUB.NE R4,R8
    MOVBS 3(R5),R4
    ADD.EQ R4,R9
    SUB.NE R4,R9
    MOVM.IA [R6,R7,R8,R9],(R3)
    SUB.S $1,R14
    BNE rpfix
    RET
