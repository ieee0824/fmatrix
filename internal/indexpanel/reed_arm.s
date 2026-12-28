//go:build arm.6 && armprobe && !purego && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// Each bit i appends one ID to b.row[i]. CLZ yields 31-i, so address
// cursors with negative scaled offsets from cursor[31]. Only this
// NOSPLIT body sees raw cursor addresses. Return 32 ordinary counts.
#define REED_PUSH(w,hit,done) \
    CMP $0,w; BEQ done; \
hit: CLZ w,R8; WORD $0xe7119108; BIC.S R12>>R8,w; MOVB.P R3,1(R9); \
    WORD $0xe7019108; BNE hit; \
done: ADD $1,R3
// LDR R9,[R1,-R8,LSL #2] and STR R9,[R1,-R8,LSL #2].
#define UNBASE(v) SUB R2,v; ADD $128,R2

TEXT ·reedScatterARM(SB),NOSPLIT,$0-8
    MOVW b+0(FP),R0
    ADD $1024,R0,R1
    ADD $1152,R0,R4
    MOVW $4,R2
init:
    ADD $128,R4,R5
    ADD $128,R5,R6
    ADD $128,R6,R7
    ADD $128,R7,R8
    ADD $128,R8,R9
    ADD $128,R9,R11
    ADD $128,R11,R12
    MOVM.IA.W [R4-R9,R11,R12],(R1)
    ADD $128,R12,R4
    SUB.S $1,R2
    BNE init
    SUB $4,R1
    MOVW limit+4(FP),R2
    MOVW $0,R3
    MOVW $0x80000000,R12
scan:
    MOVM.IA.W (R0),[R4-R7]
    REED_PUSH(R4,hit0,done0)
    REED_PUSH(R5,hit1,done1)
    REED_PUSH(R6,hit2,done2)
    REED_PUSH(R7,hit3,done3)
    CMP R2,R3
    BNE scan
    ADD $4,R1,R2
    SUB $124,R1
    MOVW $4,R3
lengths:
    MOVM.IA (R1),[R4-R9,R11,R12]
    UNBASE(R4); UNBASE(R5); UNBASE(R6); UNBASE(R7)
    UNBASE(R8); UNBASE(R9); UNBASE(R11); UNBASE(R12)
    MOVM.IA.W [R4-R9,R11,R12],(R1)
    SUB.S $1,R3
    BNE lengths
    RET

// One block, 1..32 rows. R0/R1 are the two output cursors, R2 and R3
// point to the current count and IDs, R4 counts remaining rows. R11
// accumulates the raw number of IDs. No control flow uses an input ID.
TEXT ·reedEmitARM(SB),NOSPLIT,$4-32
    MOVW b+0(FP),R2
    ADD $1024,R2
    ADD $128,R2,R3
    MOVW first+16(FP),R12
    ADD R12<<2,R2
    ADD R12<<7,R3
    MOVW n+12(FP),R4
    MOVW dst+4(FP),R0
    MOVW capacity+8(FP),R1
    ADD R0,R1
    MOVW $0,R11
step:
    MOVW (R2),R5
    MOVW $1,R6
    CMP $128,R5
    BHS long
    CMP $8,R5
    BHI normal
    CMP $1,R4
    BEQ singleton
    MOVW 4(R2),R8
    CMP R5,R8
    BNE singleton
    // Compare only the live bytes. Unused bytes may contain stale
    // IDs, or raw input from the scratch area of a short block.
equal:
    CMP $0,R5
    BEQ matched
    ADD R6<<7,R3,R8
    MOVW (R3),R9
    MOVW (R8),R12
    EOR R9,R12
    CMP $4,R5
    BLT narrow
    CMP $0,R12
    BNE mismatch
    CMP $4,R5
    BEQ matched
    MOVW 4(R3),R9
    MOVW 4(R8),R12
    EOR R9,R12
    RSB $8,R5,R14
    B partial
narrow:
    RSB $4,R5,R14
partial:
    MOVW R14<<3,R14
    MOVW R12<<R14,R12
    CMP $0,R12
    BNE mismatch
matched:
    ADD $1,R6
    CMP R4,R6
    BEQ repeated
    WORD $0xe7928106 // LDR R8,[R2,R6,LSL #2]
    CMP R5,R8
    BEQ equal
    B repeated
mismatch:
    CMP $1,R6
    BNE repeated
    // The first two widths agree but the rows differ.
    MOVW $2,R6
    CMP $2,R4
    BEQ grouped
    MOVW 8(R2),R8
    CMP R5,R8
    BNE grouped
    MOVW $3,R6
    CMP $3,R4
    BEQ grouped
    MOVW 12(R2),R8
    CMP R5,R8
    MOVW.EQ $4,R6
    B grouped
singleton:
    CMP $4,R5
    BLT normal
grouped:
    MUL R6,R5,R9
    TST $3,R5
    BEQ line
    TST $3,R9
    BEQ across
line:
    RSB $3,R6,R7
    SUB R5<<2,R7
    B ordinary
normal:
    MOVW R5,R7
    MOVW R5,R9
ordinary:
    MOVW R6,R14
    ADD R9,R11
    SUB R0,R1,R8
    CMP R9,R8
    BLS short
    MOVB.W R7,-1(R1)
    ADD R6<<2,R2
    SUB R6,R4
    B emit
repeated:
    RSB $0,R6,R14
    MUL R6,R5,R9
    ADD R9,R11
    SUB R0,R1,R8
    ADD $1,R5,R9
    CMP R9,R8
    BLS short
    MOVW $-34,R7
    SUB R5,R7
    MOVB.W R7,-1(R1)
    MOVB.W R6,-1(R1)
    ADD R6<<2,R2
    SUB R6,R4
    // Emit just the last row, known to match the first.
    ADD R6<<7,R3
    SUB $128,R3
    MOVW $1,R6
emit:
    MOVW R3,R7
    SUB.S $4,R5,R8
    BLT suffix
words:
    MOVW.P 4(R7),R9
    MOVW.P R9,4(R0)
    SUB.S $4,R8
    BGE words
suffix:
    ADD.S $4,R8
    BEQ next
bytes:
    MOVBU.P 1(R7),R9
    MOVB.W R9,-1(R1)
    SUB.S $1,R8
    BNE bytes
next:
    ADD $128,R3
    SUB.S $1,R6
    BNE emit
    CMP $0,R4
    BNE step
    B done
across:
    // Each group spans a whole number of words, even though the
    // individual row boundaries may be unaligned.
    MOVW R6,R14
    ADD R9,R11
    SUB R0,R1,R8
    CMP R9,R8
    BLS short
    MOVW $-40,R7
    SUB R5<<1,R7
    SUB R6>>1,R7
    MOVB.W R7,-1(R1)
    ADD R6<<2,R2
    SUB R6,R4
acrossRow:
    MOVW R3,R7
    MOVW R5,R8
acrossID:
    MOVBU.P 1(R7),R9
    MOVB.P R9,1(R0)
    SUB.S $1,R8
    BNE acrossID
    ADD $128,R3
    SUB.S $1,R6
    BNE acrossRow
    CMP $0,R4
    BNE step
done:
    MOVW b+0(FP),R8
    MOVW R14,1020(R8)
    MOVW dst+4(FP),R7
    SUB R7,R0
    MOVW capacity+8(FP),R8
    ADD R7,R8
    SUB R1,R8
    MOVW R0,head+20(FP)
    MOVW R8,trail+24(FP)
    MOVW R11,raw+28(FP)
    RET
short:
    MOVW $-1,R0
    B fail
long:
    MOVW $-2,R0
fail:
    MOVW $0,R8
    MOVW R0,head+20(FP)
    MOVW R8,trail+24(FP)
    MOVW R8,raw+28(FP)
    RET
