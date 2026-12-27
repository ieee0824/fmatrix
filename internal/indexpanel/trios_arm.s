//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && !purego

#include "textflag.h"
#include "pitch_scan.h"

// Low and high nibbles locate one term in each 16-entry table.
// R2, R4, R12 are the three source bases. All LDRD addresses
// are aligned. Only three one-byte masks are read per output word.
#define CLO MOVBU.P 1(R1),R11; AND $15,R11,R5; MOVW R5<<3,R5
#define CHI AND $240,R11,R5; MOVW R5>>1,R5; ADD $128,R5
#define CADD WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·trioJoinARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW masks+4(FP),R1
    MOVW tmp+8(FP),R2
    MOVW q+12(FP),R3
    ADD $256,R2,R4
    ADD $512,R2,R12
joinThree:
    CLO
    WORD $0xe18280d5
    CHI
    WORD $0xe18260d5
    CADD
    CLO
    WORD $0xe18460d5
    CADD
    CHI
    WORD $0xe18460d5
    CADD
    CLO
    WORD $0xe18c60d5
    CADD
    CHI
    WORD $0xe18c60d5
    CADD
    MOVM.IA.W [R8,R9],(R0)
    SUB.S $1,R3
    BNE joinThree
    RET

#define CSTART MOVW R12,R2; MOVW $0,R8; MOVW $0,R9
#define CEND(label) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14; BNE label; RET

// Dispatch once per matrix. Larger unrolls are shared with twins.
TEXT ·trioShortARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R12
    MOVW m+12(FP),R14
    MOVW pitchB+16(FP),R3
    MOVW ng+20(FP),R4
    CMP $1,R4
    BEQ oneGroup
    CMP $2,R4
    BEQ twoGroups
    CMP $3,R4
    BEQ threeGroups
    CMP $4,R4
    BEQ fourGroups
    CMP $5,R4
    BEQ fiveGroups
    CMP $6,R4
    BEQ sixGroups
sevenGroups:
    CSTART
    PITCH_FOUR
    PITCH_BYTE
    PITCH_BYTE
    PITCH_BYTE
    CEND(sevenGroups)
sixGroups:
    CSTART
    PITCH_FOUR
    PITCH_BYTE
    PITCH_BYTE
    CEND(sixGroups)
fiveGroups:
    CSTART
    PITCH_FOUR
    PITCH_BYTE
    CEND(fiveGroups)
fourGroups:
    CSTART
    PITCH_FOUR
    CEND(fourGroups)
threeGroups:
    CSTART
    PITCH_BYTE
    PITCH_BYTE
    PITCH_BYTE
    CEND(threeGroups)
twoGroups:
    CSTART
    PITCH_BYTE
    PITCH_BYTE
    CEND(twoGroups)
oneGroup:
    CSTART
    PITCH_BYTE
    CEND(oneGroup)

// The 64-column control is half the row body of cutLUTARM.
#define LOOK WORD $0xe18260d5; CADD
#define NIBBLES \
    MOVBU.P 1(R1),R11; AND $15,R11,R5; MOVW R5<<3,R5; LOOK; \
    ADD $128,R2; AND $240,R11,R5; MOVW R5>>1,R5; LOOK; ADD $128,R2
#define NIBBLE4 NIBBLES; NIBBLES; NIBBLES; NIBBLES

TEXT ·trioFull64ARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R12
    MOVW m+12(FP),R14
    MOVW width+16(FP),R3
    CMP $4,R3
    BEQ nibbles
    MOVW $2048,R3
bytes:
    CSTART
    PITCH_FOUR
    PITCH_FOUR
    CEND(bytes)
nibbles:
    CSTART
    NIBBLE4
    NIBBLE4
    CEND(nibbles)
