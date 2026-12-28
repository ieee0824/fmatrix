//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && !purego

#include "textflag.h"

// R0 table, R1 next instruction, R2 remaining count, R3 255<<3.
// R4,R5,R11 hold up to four triples. R12,R14 alternate as offsets.
// R6:R7 and R8:R9 always read the old x and y before STRD to z.
#define X12 WORD $0xe18060dc
#define X14 WORD $0xe18060de
#define Y12 WORD $0xe18080dc
#define Y14 WORD $0xe18080de
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define SAVE12 WORD $0xe18080fc
#define SAVE14 WORD $0xe18080fe

// Little endian words: x0 y0 z0 x1 | y1 z1 x2 y2 | z2 x3 y3 z3.
// Extract the next x before the sums, but never read the next table
// entry before the preceding store. FIRST needs four bytes, SECOND
// needs seven. Their last extraction is valid only with a successor.
#define FIRST \
    AND R4<<3,R3,R12; AND R4>>5,R3,R14; X12; AND R4>>13,R3,R12; \
    Y14; AND R4>>21,R3,R14; SUM; SAVE12
#define SECOND \
    AND R5<<3,R3,R12; X14; AND R5>>5,R3,R14; \
    Y12; AND R5>>13,R3,R12; SUM; SAVE14

TEXT ·reclaimTableARM(SB),NOSPLIT,$4-12
    MOVW w+0(FP),R0
    MOVW program+4(FP),R1
    MOVW n+8(FP),R2
    MOVW $255,R3
    MOVW R3<<3,R3
align:
    TST $3,R1
    BNE peel
    SUB.S $4,R2
    BMI tail
four:
    MOVM.IA.W (R1),[R4,R5,R11]
    FIRST
    SECOND
    AND R5>>21,R3,R14
    X12
    AND R11<<3,R3,R12
    Y14
    AND R11>>5,R3,R14
    SUM
    SAVE12
    AND R11>>13,R3,R12
    X14
    AND R11>>21,R3,R14
    Y12
    SUB.S $4,R2
    SUM
    SAVE14
    BGE four
tail:
    ADD.S $4,R2
    BEQ done
    CMP $2,R2
    BLO one
    BEQ two
    // Nine bytes. Do not load a third full word.
    MOVM.IA.W (R1),[R4,R5]
    MOVBU (R1),R11
    FIRST
    SECOND
    AND R5>>21,R3,R14
    X12
    AND R11<<3,R3,R12
    Y14
    SUM
    SAVE12
done:
    RET
two:
    MOVW.P 4(R1),R4
    MOVHU (R1),R5
    FIRST
    AND R5<<3,R3,R12
    X14
    AND R5>>5,R3,R14
    Y12
    SUM
    SAVE14
    RET
one:
    MOVHU.P 2(R1),R4
    MOVBU (R1),R11
    AND R4<<3,R3,R12
    AND R4>>5,R3,R14
    X12
    AND R11<<3,R3,R12
    Y14
    SUM
    SAVE12
    RET
peel:
    // Each triple advances by -1 modulo 4. At most three iterations.
    MOVBU.P 1(R1),R4
    MOVBU.P 1(R1),R5
    MOVBU.P 1(R1),R11
    MOVW R4<<3,R12
    MOVW R5<<3,R14
    X12
    MOVW R11<<3,R12
    Y14
    SUB.S $1,R2
    SUM
    SAVE12
    BNE align
    RET
