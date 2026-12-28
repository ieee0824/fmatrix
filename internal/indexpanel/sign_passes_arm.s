//go:build arm.6 && !purego && (!armprobe || passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

#include "trit_signs_table.h"

// R0 = running int16 vector pairs at the back of dst; R1 = left
// stream; R2 = table; R5 = final output; R14 = remaining rows.
// R8:R9 are four independent int16 accumulators in order 0,2,1,3.
// Across 128 columns, every partial sum is bounded by 128*128.

// Four ranks of length 5 and two of length 6 fit exactly in a word.
// Leave at least the table-base adjustment between LDRD and SADD16.
#define FIRST WORD $0xe18280d4; ADD $256,R2
#define NEXT WORD $0xe18260d4; ADD $256,R2; PLUS
#define SIX(first,adjust) \
    AND R3<<3,R11,R4; first; AND R3>>2,R11,R4; NEXT; \
    AND R3>>7,R11,R4; NEXT; AND R3>>12,R11,R4; NEXT; \
    AND R3>>17,R12,R4; WORD $0xe18260d4; ADD $512,R2; PLUS; \
    AND R3>>23,R12,R4; WORD $0xe18260d4; adjust; PLUS
#define ADVANCE ADD $512,R2
#define RESTORE SUB $3584,R2
#define RAW(first,stride) \
    MOVW.P 4(R1),R3; SIX(first,ADVANCE); \
    MOVW.P stride(R1),R3; SIX(NEXT,RESTORE)

// Keep the pointer in R2 across rows. Displacements are positive
// magnitudes in units of 8 bytes. The kernel fixes the direction.
// Fetch group 0,2,4,6,8,10,11,9,7,5,3,1 in order. Each LDRD
// changes R2 and the next offset is prepared before the addition.
#define START WORD $0xe12280d4
#define BACK4 WORD $0xe12260d4
#define FWD4 WORD $0xe1a260d4
#define BACK12 WORD $0xe12260dc
#define FWD12 WORD $0xe1a260dc
#define AGAIN BACK4; AND R3>>5,R11,R12; PLUS
#define INITIAL START; AND R3>>5,R11,R12
#define STEPS(first,stride) \
    MOVW.P 4(R1),R3; AND R3<<3,R11,R4; first; \
    FWD12; AND R3>>13,R11,R4; PLUS; \
    FWD4; AND R3>>21,R11,R12; PLUS; \
    FWD12; MOVW.P 4(R1),R3; PLUS; \
    AND R3<<3,R11,R4; FWD4; AND R3>>5,R11,R12; PLUS; \
    FWD12; AND R3>>13,R11,R4; PLUS; \
    FWD4; AND R3>>21,R11,R12; PLUS; \
    BACK12; MOVW.P stride(R1),R3; PLUS; \
    AND R3<<3,R11,R4; BACK4; AND R3>>5,R11,R12; PLUS; \
    BACK12; AND R3>>13,R11,R4; PLUS; \
    BACK4; AND R3>>21,R11,R12; PLUS; \
    BACK12; SUB.S $1,R14; PLUS

TEXT ·signPassesARM(SB),NOSPLIT,$16-24
    MOVW b+8(FP),R1
    MOVW $0,R3
stage:
    MOVW R3,start-8(SP)
    ADD $256,R1,R4
    MOVW R4,stop-16(SP)
    MOVW w+12(FP),R0
block:
    ADD $80,R1,R4
    MOVW R4,next-4(SP)
five:
    LOW3; EXTRA(12); EXTRA(16); NEGATE
    G32
    ADD $20,R1
    MOVW next-4(SP),R14
    CMP R14,R1
    BNE five
    ADD $48,R1,R4
    MOVW R4,sixEnd-12(SP)
six:
    LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
    G64
    ADD $24,R1
    MOVW sixEnd-12(SP),R14
    CMP R14,R1
    BNE six
    MOVW stop-16(SP),R14
    CMP R14,R1
    BNE block

    MOVW dst+0(FP),R5
    MOVW m+16(FP),R14
    ADD R14<<3,R5,R0
    MOVW a+4(FP),R1
    MOVW w+12(FP),R2
    MOVW start-8(SP),R3
    MOVW mode+20(FP),R4
    CMP $2,R4
    BHS step
    MOVW $248,R11
    MOVW $504,R12
    CMP $0,R3
    BNE rawSecond
    CMP $0,R4
    BNE rawPass
rawRow:
    RAW(FIRST,12)
    STORE
    SUB.S $1,R14
    BNE rawRow
    B resume
rawPass:
    RAW(FIRST,4)
    STORE
    SUB.S $1,R14
    BNE rawPass
    B resume
rawSecond:
    CMP $0,R4
    BNE rawSkip
    ADD $8,R1
rawRow2:
    MOVM.IA.W (R0),[R8,R9]
    RAW(NEXT,12)
    EMIT
    SUB.S $1,R14
    BNE rawRow2
    RET
rawSkip:
    ADD R14<<3,R1
rawPass2:
    MOVM.IA.W (R0),[R8,R9]
    RAW(NEXT,4)
    EMIT
    SUB.S $1,R14
    BNE rawPass2
    RET

step:
    ADD $256,R2
    MOVW $2048,R11
    SUB $8,R11
    CMP $0,R3
    BNE stepSecond
    CMP $2,R4
    BNE stepPass
stepRow:
    STEPS(INITIAL,16)
    STORE
    BNE stepRow
    B resume
stepPass:
    STEPS(INITIAL,4)
    STORE
    BNE stepPass
resume:
    MOVW stop-16(SP),R1
    MOVW $1,R3
    B stage
stepSecond:
    CMP $2,R4
    BNE stepSkip
    ADD $12,R1
stepRow2:
    MOVM.IA.W (R0),[R8,R9]
    STEPS(AGAIN,16)
    EMIT
    BNE stepRow2
    RET
stepSkip:
    ADD R14<<3,R1
    ADD R14<<2,R1
stepPass2:
    MOVM.IA.W (R0),[R8,R9]
    STEPS(AGAIN,4)
    EMIT
    BNE stepPass2
    RET
