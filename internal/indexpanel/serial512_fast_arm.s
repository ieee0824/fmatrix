//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// R0: old counts, R1: low halfwords, R2: remaining low capacity,
// R3: row start, R4: high counts, R5: rows, R11: high header byte.
// The caller already reserved the headers and guarantees 1..32 rows.
TEXT ·serialFastEmit512ARM(SB),NOSPLIT,$4-24
    MOVW b+0(FP),R0
    ADD $1024,R0
    ADD $128,R0,R3
    ADD $4096,R3,R4
    MOVW dst+4(FP),R1
    MOVW tail+8(FP),R11
    MOVW room+12(FP),R2
    MOVW n+16(FP),R5
    MOVW $8,R12
    MOVW $2048,R14
row:
    MOVW.P 4(R0),R6
    MOVBU.P 1(R4),R7
    MOVW R3,R8
    ADD $128,R3
    ADD R6,R7,R9
    SUB.S R9<<1,R2
    BMI short
    MOVB.P R9,-1(R11)
    CMP $0,R6
    BEQ high
old:
    MOVBU.P 1(R8),R9
    SUB.S $1,R6
    ADD R9<<3,R12,R9
    MOVH.P R9,2(R1)
    BNE old
high:
    CMP $0,R7
    BEQ next
    MOVW R3,R8
extra:
    MOVBU.W -1(R8),R9
    SUB.S $1,R7
    ADD R9<<3,R14,R9
    MOVH.P R9,2(R1)
    BNE extra
next:
    SUB.S $1,R5
    BNE row
    MOVW room+12(FP),R0
    SUB R2,R0
    MOVW R0,written+20(FP)
    RET
short:
    MOVW $-1,R0
    MOVW R0,written+20(FP)
    RET
