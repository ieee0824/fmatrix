//go:build chainbench && !purego

#include "textflag.h"

// R2 advances through the command stream even for a backward output
// span. Each command has the IDs to subtract followed by those to add.
// The vector accumulator stays in V0 throughout the span.
#define GET4 \
    MOVHU.P 2(R2), R11; ADD R11<<4, R1, R11; VLD1 (R11), [V1.S4]

TEXT ·restoreScans4(SB),NOSPLIT,$0-40
    MOVD dst+0(FP), R0
    MOVD partial+8(FP), R1
    MOVD code+16(FP), R2
    MOVD spans+24(FP), R3
    MOVD n+32(FP), R4
    MOVD $65535, R12
span:
    MOVWU.P 4(R3), R5
    AND $65535, R5, R6
    LSR $16, R5, R7
    MOVD $16, R8
    CMP R6, R7
    BHS first
    MOVD $-16, R8
first:
    ADD R6<<4, R0, R6
    ADD R7<<4, R0, R7
    MOVHU.P 2(R2), R10
    CBZ R10, zero
    MOVHU.P 2(R2), R11
    ADD R11<<4, R1, R11
    VLD1 (R11), [V0.S4]
    SUBS $1, R10
    BEQ store
add:
    GET4
    VADD V1.S4, V0.S4, V0.S4
    SUBS $1, R10
    BNE add
store:
    VST1 [V0.S4], (R6)
    CMP R6, R7
    BEQ endspan
    ADD R8, R6
    MOVHU.P 2(R2), R10
    CMP R12, R10
    BEQ wide
    AND $255, R10, R9
    LSR $8, R10, R10
counts:
    CBZ R9, positive
subtract:
    GET4
    VSUB V1.S4, V0.S4, V0.S4
    SUBS $1, R9
    BNE subtract
positive:
    CBNZ R10, add
    B store
endspan:
    SUBS $1, R4
    BNE span
    RET
zero:
    VEOR V0.B16, V0.B16, V0.B16
    B store
wide:
    MOVHU.P 2(R2), R9
    MOVHU.P 2(R2), R10
    B counts
