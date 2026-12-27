//go:build arm.6 && armprobe && cutsprobe && !purego

#include "textflag.h"

// A two-byte or three-byte signed stream. The first byte selects
// a root sum and the sign of the first subtree. R14 is saved by Go.
#define CUTMORE \
    MOVBU.P 1(R1),R5; MOVW R5<<3,R5; WORD $0xe18260d5; \
    WORD $0xe6188f16; WORD $0xe6199f17
#define CUTFIRST \
    MOVBU.P 1(R1),R5; AND $128,R5,R11; ADD R11>>4,R12,R11; \
    MOVM.IA (R11),[R3,R4]; MOVW R5<<3,R5; WORD $0xe18280d5; \
    WORD $0xe6188f13; WORD $0xe6199f14
#define CUTWRITE \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; \
    MOVW R9->16,R9; MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14

TEXT ·cutRowsARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R14
    MOVW width+16(FP),R3
    ADD $2048,R2,R12
    CMP $2,R3
    BLO blocks
    BHI three
two:
    CUTFIRST
    CUTMORE
    CUTWRITE
    BNE two
    RET
three:
    CUTFIRST
    CUTMORE
    CUTMORE
    CUTWRITE
    BNE three
    RET
blocks:
    MOVBU.P 1(R1),R5
    MOVBU 1(R1),R11
    CMP R11,R5
    MOVW R5<<3,R5
    WORD $0xe18280d5
    CUTMORE
    CUTMORE
    // Carry set when first >= last. Sum the 3 terms into K0,
    // otherwise subtract them from K1. SADD16/SSUB16 preserve C.
    MOVW.CS 0(R12),R3
    MOVW.CS 4(R12),R4
    MOVW.CC 8(R12),R3
    MOVW.CC 12(R12),R4
    WORD $0x26188f13
    WORD $0x26199f14
    WORD $0x36138f78
    WORD $0x36149f79
    CUTWRITE
    BNE blocks
    RET

// One 128-column row always consumes 16 bytes. The four-bit variant
// consumes two tables per byte. SADD16 is exact for all 128 terms.
#define LUTNEXT \
    WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17
#define LUTBYTE \
    MOVBU.P 1(R1),R5; MOVW R5<<3,R5; LUTNEXT; ADD $2048,R2
#define LUTPAIR \
    MOVBU.P 1(R1),R11; AND $15,R11,R5; MOVW R5<<3,R5; LUTNEXT; \
    ADD $128,R2; AND $240,R11,R5; MOVW R5>>1,R5; LUTNEXT; ADD $128,R2
#define LUTSTART MOVW R12,R2; MOVW $0,R8; MOVW $0,R9
#define LUT4BYTE LUTBYTE; LUTBYTE; LUTBYTE; LUTBYTE
#define LUT4PAIR LUTPAIR; LUTPAIR; LUTPAIR; LUTPAIR

TEXT ·cutLUTARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R12
    MOVW n+12(FP),R14
    MOVW width+16(FP),R3
    CMP $4,R3
    BEQ four
eight:
    LUTSTART
    LUT4BYTE
    LUT4BYTE
    LUT4BYTE
    LUT4BYTE
    CUTWRITE
    BNE eight
    RET
four:
    LUTSTART
    LUT4PAIR
    LUT4PAIR
    LUT4PAIR
    LUT4PAIR
    CUTWRITE
    BNE four
    RET

// Four signed 14-bit lanes. Each pair of lanes in a 32-bit word
// is sign extended with ((v & 0x3fff) ^ 0x2000) - 0x2000.
// R12 points to one of the two constants minus 2048.
// R3,R4 keep max(a,c),min(a,c). Compute the sum of the endpoints;
// the middle index and its subtree end determine the two signs.
#define EXTEND67 \
    AND R5,R6; AND R5,R7; EOR R11,R6; EOR R11,R7; \
    WORD $0xe6166f7b; WORD $0xe6177f7b
#define EXTEND89 \
    AND R5,R8; AND R5,R9; EOR R11,R8; EOR R11,R9; \
    WORD $0xe6188f7b; WORD $0xe6199f7b
#define TAGMASKS MOVW $0x3fff3fff,R5; MOVW $0x20002000,R11

TEXT ·cutTaggedARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R14
tagrow:
    MOVBU.P 3(R1),R5
    MOVBU -1(R1),R11
    CMP R11,R5
    MOVW.CS R5,R3
    MOVW.CS R11,R4
    MOVW.CC R11,R3
    MOVW.CC R5,R4
    MOVW R2,R12
    ADD.CC $8,R12
    MOVW R5<<3,R5
    WORD $0xe18280d5
    MOVW R11<<3,R5
    WORD $0xe18260d5
    TAGMASKS
    EXTEND67
    EXTEND89
    WORD $0xe6188f16
    WORD $0xe6199f17
    MOVBU -2(R1),R5
    CMP R4,R5
    MOVW R5<<3,R5
    WORD $0xe18260d5
    BLO ancestor
    TAGMASKS
    EXTEND67
    // b == low gives x+y+z. b > low gives x-y+z.
    WORD $0x06188f16
    WORD $0x06199f17
    WORD $0x86188f76
    WORD $0x86199f77
    B taggedout
ancestor:
    // b < low. Reconstruct the four consecutive pairs of tag bits.
    MOVW R6>>14,R5
    AND $3,R5
    MOVW R6>>30,R11
    ORR R11<<2,R5
    MOVW R7>>14,R11
    AND $3,R11
    ORR R11<<4,R5
    MOVW R7>>30,R11
    ORR R11<<6,R5
    CMP R3,R5
    TAGMASKS
    EXTEND67
    // If b contains both endpoints use y-x-z, else x+y+z.
    WORD $0x26168f78
    WORD $0x26179f79
    WORD $0x36188f16
    WORD $0x36199f17
taggedout:
    MOVW 2048(R12),R3
    MOVW 2052(R12),R4
    CMP R2,R12
    WORD $0x06188f13
    WORD $0x06199f14
    WORD $0x16138f78
    WORD $0x16149f79
    CUTWRITE
    BNE tagrow
    RET
