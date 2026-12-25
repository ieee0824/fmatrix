//go:build chainbench && !purego

#include "textflag.h"

// R2 walks 16-bit indices; the temporary rows are 16 bytes each.
#define FIRST \
    MOVHU.P 2(R2),R7; ADD R7<<4,R1,R7; VLD1 (R7),[V0.S4]
#define EXTRA \
    MOVHU.P 2(R2),R8; ADD R8<<4,R1,R8; \
    VLD1 (R8),[V1.S4]; VADD V1.S4,V0.S4,V0.S4
TEXT ·gatherClasses4(SB),NOSPLIT,$0-48
    MOVD dst+0(FP),R0
    MOVD partial+8(FP),R1
    MOVD ids+16(FP),R2
    MOVD ends+24(FP),R3
    MOVD m+32(FP),R4
    MOVD degree+40(FP),R5
    CMP $2,R5
    BEQ two
    CMP $1,R5
    BEQ one
    MOVD R2,R6
next:
    CBZ R5,variable
    ADD R5<<1,R2,R9
    B nonempty
variable:
    MOVWU.P 4(R3),R9
    ADD R9<<1,R6,R9
    CMP R2,R9
    BEQ empty
nonempty:
    FIRST
    CMP R2,R9
    BEQ store
sum:
    EXTRA
    CMP R2,R9
    BNE sum
store:
    VST1.P [V0.S4],16(R0)
    SUBS $1,R4
    BNE next
    RET
empty:
    VEOR V0.B16,V0.B16,V0.B16
    B store
one:
    FIRST
    VST1.P [V0.S4],16(R0)
    SUBS $1,R4
    BNE one
    RET
two:
    MOVHU.P 2(R2),R7
    MOVHU.P 2(R2),R8
    ADD R7<<4,R1,R7
    ADD R8<<4,R1,R8
    VLD1 (R7),[V0.S4]
    VLD1 (R8),[V1.S4]
    VADD V1.S4,V0.S4,V0.S4
    VST1.P [V0.S4],16(R0)
    SUBS $1,R4
    BNE two
    RET
