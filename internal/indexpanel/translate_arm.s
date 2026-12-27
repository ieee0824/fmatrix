//go:build arm.6 && !purego && (!armprobe || translateprobe)

#include "textflag.h"

// All source and output rows are aligned int32 quadruples. The
// non-unit path steps by one or two rows in either direction.
// Do not use R10 (g). R14 is saved by the nonzero frame.
#define SHFWD \
    MOVM.IA.W (R1),[R4-R7]; \
    ADD R8,R4; ADD R9,R5; ADD R11,R6; ADD R12,R7; \
    MOVM.IA.W [R4-R7],(R0)

TEXT ·translateRowsARM(SB),NOSPLIT,$4-28
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW delta+8(FP),R2
    MOVM.IA (R2),[R8,R9,R11,R12]
    MOVW count+12(FP),R2
    MOVW readStride+16(FP),R3
    MOVW minus+24(FP),R14
    CMP $0,R14
    MOVW writeStride+20(FP),R14
    BNE shrminus
    CMP $16,R3
    BNE shrplus
    CMP $4,R2
    BLO shrrest
shrbulk:
    SHFWD
    SHFWD
    SHFWD
    SHFWD
    SUB $4,R2
    CMP $4,R2
    BHS shrbulk
    CMP $0,R2
    BEQ shrdone
shrrest:
    SHFWD
    SUB.S $1,R2
    BNE shrrest
shrdone:
    RET
shrplus:
    MOVM.IA (R1),[R4-R7]
    ADD R3,R1
    ADD R8,R4
    ADD R9,R5
    ADD R11,R6
    ADD R12,R7
    MOVM.IA [R4-R7],(R0)
    ADD R14,R0
    SUB.S $1,R2
    BNE shrplus
    RET
shrminus:
    MOVM.IA (R1),[R4-R7]
    ADD R3,R1
    SUB R4,R8,R4
    SUB R5,R9,R5
    SUB R6,R11,R6
    SUB R7,R12,R7
    MOVM.IA [R4-R7],(R0)
    ADD R14,R0
    SUB.S $1,R2
    BNE shrminus
    RET
