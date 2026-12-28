//go:build arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// R0 is biased only in this leaf. IDs 1..255 address mask[0..254]
// with scaled offsets and no per-instruction decrements. Load the
// three program bytes independently, including the final unaligned
// triple. R11 collects conflicts for all 32 rows until return.
TEXT ·reclaimConflictsARM(SB),NOSPLIT,$0-16
    MOVW b+0(FP),R0
    SUB $4,R0
    MOVW program+4(FP),R1
    MOVW count+8(FP),R2
    MOVW $0,R11
step:
    MOVBU.P 1(R1),R3
    MOVBU.P 1(R1),R4
    WORD $0xe7906103 // LDR R6,[R0,R3,LSL #2]
    WORD $0xe7907104 // LDR R7,[R0,R4,LSL #2]
    MOVBU.P 1(R1),R5
    AND.S R6,R7,R8
    BNE hit
    // No child changes. Still reject any old user of z.
    WORD $0xe7909105 // LDR R9,[R0,R5,LSL #2]
    SUB.S $1,R2
    ORR R9,R11
    BNE step
done:
    MOVW R11,bad+12(FP)
    RET
hit:
    EOR R8,R6
    EOR R8,R7
    WORD $0xe7806103 // STR R6,[R0,R3,LSL #2]
    WORD $0xe7807104 // STR R7,[R0,R4,LSL #2]
    SUB.S $1,R2
    // z may equal x or y. Read its post-consumption value before
    // storing the new parent, including when that value is nonzero.
    WORD $0xe7909105 // LDR R9,[R0,R5,LSL #2]
    WORD $0xe7808105 // STR R8,[R0,R5,LSL #2]
    ORR R9,R11
    BNE step
    B done
