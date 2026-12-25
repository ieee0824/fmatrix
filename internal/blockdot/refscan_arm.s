//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// ARM1176 has no NEON. R4-R7 hold the current four output columns.
// The two counters and the code stream fit in registers in both loops.
#define GET4 \
    MOVHU.P 2(R2), R8; ADD R8<<4, R1, R8; MOVM.IA (R8), [R8,R9,R11,R12]

TEXT ·restoreScans4(SB),NOSPLIT,$16-20
    MOVW partial+4(FP), R1
    MOVW code+8(FP), R2
    MOVW spans+12(FP), R3
    MOVW n+16(FP), R12
    ADD R12<<2, R3, R11
    MOVW R11, stop-4(SP)
span:
    MOVW.P 4(R3), R8
    MOVW R3, next-8(SP)
    MOVW dst+0(FP), R0
    MOVW R8<<16, R9
    MOVW R8>>16, R12
    ADD R12<<4, R0, R11
    ADD R9>>12, R0, R0
    MOVW R11, last-12(SP)
    MOVW $16, R9
    CMP R0, R11
    MOVW.CC $-16, R9
    MOVW R9, step-16(SP)
    MOVHU.P 2(R2), R14
    CMP $0, R14
    BEQ zero
    MOVHU.P 2(R2), R8
    ADD R8<<4, R1, R8
    MOVM.IA (R8), [R4-R7]
    SUB.S $1, R14
    BEQ store
add:
    GET4
    ADD R8, R4
    ADD R9, R5
    ADD R11, R6
    ADD R12, R7
    SUB.S $1, R14
    BNE add
store:
    MOVM.IA [R4-R7], (R0)
    MOVW last-12(SP), R3
    CMP R0, R3
    BEQ endspan
    MOVW step-16(SP), R8
    ADD R8, R0
    MOVHU.P 2(R2), R14
    CMP $65535, R14
    BEQ wide
    AND $255, R14, R3
    MOVW R14>>8, R14
counts:
    CMP $0, R3
    BEQ positive
subtract:
    GET4
    SUB R8, R4
    SUB R9, R5
    SUB R11, R6
    SUB R12, R7
    SUB.S $1, R3
    BNE subtract
positive:
    CMP $0, R14
    BNE add
    B store
endspan:
    MOVW next-8(SP), R3
    MOVW stop-4(SP), R12
    CMP R3, R12
    BNE span
    RET
zero:
    MOVW $0, R4
    MOVW $0, R5
    MOVW $0, R6
    MOVW $0, R7
    B store
wide:
    MOVHU.P 2(R2), R3
    MOVHU.P 2(R2), R14
    B counts
