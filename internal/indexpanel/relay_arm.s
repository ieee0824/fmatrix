//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && !purego

#include "textflag.h"

// Low and high bytes are the local host and omitted table IDs. The
// respective LDRDs read four signed lanes each. Only an original host
// entry is ever a source. Finish all appended entries before any rewrite.
#define TAKE \
    MOVHU.P 2(R2),R5; \
    AND R5<<3,R11,R12; AND R5>>5,R11,R14; \
    WORD $0xe18080dc; WORD $0xe18160de
#define JOIN WORD $0xe6188f16; WORD $0xe6199f17

TEXT ·relayPairsARM(SB),NOSPLIT,$4-24
    MOVW base+0(FP),R0
    MOVW donor+4(FP),R1
    MOVW pairs+8(FP),R2
    MOVW added+12(FP),R3
    MOVW end+20(FP),R4
    MOVW $0x7f8,R11
    CMP $0,R3
    BEQ change
extend:
    TAKE
    SUB.S $1,R3
    JOIN
    MOVM.IA.W [R8,R9],(R4)
    BNE extend
change:
    MOVW replaced+16(FP),R3
    CMP $0,R3
    BEQ done
rewrite:
    TAKE
    ADD R12,R0,R12
    SUB.S $1,R3
    JOIN
    MOVM.IA [R8,R9],(R12)
    BNE rewrite
done:
    RET

// Events follow each 16-bit count as [row within 256, donor ID].
// SXTAH adds a sign-extended low or rotated high halfword to int32.
// R10 is the Go g pointer. Keep all four destinations distinct.
TEXT ·relayFixARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW fix+4(FP),R1
    MOVW donor+8(FP),R2
    MOVW tiles+12(FP),R3
    MOVW $0x7f8,R4
tile:
    MOVHU.P 2(R1),R5
    CMP $0,R5
    BEQ advance
one:
    MOVHU.P 2(R1),R6
    AND R6>>5,R4,R7
    AND $255,R6,R6
    WORD $0xe18280d7
    ADD R6<<4,R0,R6
    MOVM.IA (R6),[R7,R11,R12,R14]
    SUB.S $1,R5
    WORD $0xe6b77078
    WORD $0xe6bbb878
    WORD $0xe6bcc079
    WORD $0xe6bee879
    MOVM.IA [R7,R11,R12,R14],(R6)
    BNE one
advance:
    ADD $4096,R0
    SUB.S $1,R3
    BNE tile
    RET
