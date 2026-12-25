//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// No vector extension on ARM1176. The four column sums are R4-R7.
// A fixed degree of 1 or 2 makes the row-end array unnecessary.
#define FIRST \
    MOVHU.P 2(R2),R8; ADD R8<<4,R1,R8; MOVM.IA (R8),[R4-R7]
#define EXTRA \
    MOVHU.P 2(R2),R8; ADD R8<<4,R1,R8; \
    MOVM.IA (R8),[R8,R9,R11,R12]; \
    ADD R8,R4; ADD R9,R5; ADD R11,R6; ADD R12,R7

TEXT ·gatherClasses4(SB),NOSPLIT,$8-24
    MOVW dst+0(FP),R0
    MOVW partial+4(FP),R1
    MOVW ids+8(FP),R2
    MOVW m+16(FP),R14
    MOVW degree+20(FP),R3
    CMP $2,R3
    BEQ two
    CMP $1,R3
    BEQ one
    ADD R14<<4,R0,R8
    MOVW R8,stop-4(SP)
    MOVW R2,origin-8(SP)
    CMP $0,R3
    BEQ variable
    MOVW R3<<1,R3
many:
    ADD R3,R2,R14
    FIRST
more:
    EXTRA
    CMP R2,R14
    BNE more
    MOVM.IA.W [R4-R7],(R0)
    MOVW stop-4(SP),R8
    CMP R8,R0
    BNE many
    RET

variable:
    MOVW ends+12(FP),R3
next:
    MOVW.P 4(R3),R14
    MOVW origin-8(SP),R8
    ADD R14<<1,R8,R14
    CMP R14,R2
    BEQ empty
    FIRST
    CMP R14,R2
    BEQ store
sum:
    EXTRA
    CMP R14,R2
    BNE sum
store:
    MOVM.IA.W [R4-R7],(R0)
    MOVW stop-4(SP),R8
    CMP R8,R0
    BNE next
    RET
empty:
    MOVW $0,R4
    MOVW $0,R5
    MOVW $0,R6
    MOVW $0,R7
    B store
one:
    FIRST
    MOVM.IA.W [R4-R7],(R0)
    SUB.S $1,R14
    BNE one
    RET
two:
    FIRST
    EXTRA
    MOVM.IA.W [R4-R7],(R0)
    SUB.S $1,R14
    BNE two
    RET
