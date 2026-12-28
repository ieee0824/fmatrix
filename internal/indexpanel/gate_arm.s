//go:build arm.6 && armprobe && gateprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && !purego

#include "textflag.h"

// Identical through the four-ID loop. The last SUBS leaves r-4 in
// R12. Its low bits are precisely those of r for all byte lengths.
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define SINGLE MOVBU.W -1(R1),R5; MOVW R5<<3,R5; GET; SUM
#define START \
    MOVW dst+0(FP),R0; MOVW src+4(FP),R11; MOVW table+8(FP),R2; \
    MOVW bias+12(FP),R14; MOVW size+16(FP),R1; ADD R11,R1; MOVW $2040,R3; \
row: MOVBU.W -1(R1),R12; MOVM.IA (R14),[R8,R9]; SUB.S $4,R12; BLT tail; \
    MOVW.P 4(R11),R4; \
loop: AND R4<<3,R3,R5; GET; AND R4>>5,R3,R5; SUM; GET; \
    AND R4>>13,R3,R5; SUM; GET; AND R4>>21,R3,R5; SUM; GET; SUB.S $4,R12; \
    MOVW.GE.P 4(R11),R4; SUM; BGE loop
#define FINISH \
done: WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); CMP R11,R1; BNE row; RET

// MOVS LSL #31 puts bit 1 in C and tests bit 0 for Z. None of the
// intervening instructions modifies C or Z (SADD16 writes GE).
#define TWO \
    BCC odd; MOVBU.W -1(R1),R5; MOVBU.W -1(R1),R4; MOVW R5<<3,R5; \
    GET; MOVW R4<<3,R5; SUM; GET; SUM; \
odd: BEQ done
#define PAD WORD $0; WORD $0; WORD $0; WORD $0

TEXT ·gateFlagsARM(SB),NOSPLIT,$4-20
    START
tail:
    MOVW.S R12<<31,R12
    TWO
    SINGLE
    FINISH
    PAD

// Take an odd term before the potential two-term block. Consume it last.
// This changes the order of the three additions but not their value.
TEXT ·gatePullARM(SB),NOSPLIT,$4-20
    START
tail:
    MOVW.S R12<<31,R12
    MOVBU.NE.W -1(R1),R12
    TWO
    MOVW R12<<3,R5
    GET
    SUM
    FINISH
    PAD

// Exact prime control in the same alignment class as the two variants.
TEXT ·gateShadowARM(SB),NOSPLIT,$4-20
    START
tail:
    ADD R12<<2,R12
    WORD $0xe04ff10c
    PAD
    WORD $0; WORD $0
    SINGLE
    SINGLE
    SINGLE
    FINISH
