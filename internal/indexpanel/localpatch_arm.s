//go:build arm.6 && armprobe && localpatchprobe && !purego

#include "textflag.h"

#define LOADOUT MOVBU.P 1(R1),R4; ADD R4<<4,R0,R12
#define ADDOUT \
    MOVW 0(R12),R5; MOVW 4(R12),R11; ADD R5,R6; ADD R11,R7; \
    MOVW 8(R12),R5; MOVW 12(R12),R11; ADD R5,R8; ADD R11,R9; \
    MOVM.IA [R6-R9],(R12); SUB.S $1,R3
#define INDEX MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define MORE INDEX; WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·localOneAsm(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW b+8(FP),R2
    MOVW n+12(FP),R3
one:
    LOADOUT
    MOVBU.P 1(R1),R4
    ADD R4<<2,R2,R4
    MOVB 0(R4),R6
    MOVB 1(R4),R7
    MOVB 2(R4),R8
    MOVB 3(R4),R9
    ADDOUT
    BNE one
    RET

TEXT ·localManyAsm(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R3
many:
    LOADOUT
    INDEX
    WORD $0xe18280d5
    MORE
    MORE
    WORD $0xe6bf6078
    MOVW R8->16,R7
    WORD $0xe6bf8079
    MOVW R9->16,R9
    ADDOUT
    BNE many
    RET
