//go:build arm.6 && !purego && (!armprobe || overlayprobe)

#include "textflag.h"
#include "shelf_macros_arm.h"

// R5/R7 = B[x] - B[z], held as four signed halfwords.
TEXT ·overlayExtendARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW b+8(FP),R2
    MOVW n+12(FP),R3
    MOVW (R2),R5
    SHELFHALF
    MOVW pivot+16(FP),R2
    MOVM.IA (R2),[R8,R9]
    WORD $0xe6155f78 // SSUB16 R5,R5,R8
    WORD $0xe6177f79
ovbuild:
    MOVM.IA.W (R1),[R8,R9]
    WORD $0xe6188f15
    WORD $0xe6199f17
    MOVM.IA.W [R8,R9],(R0)
    SUB.S $1,R3
    BNE ovbuild
    RET

// The stack starts at a times the pivot. Each extension adds a
// high input minus the pivot, independent of output orientation.
TEXT ·overlayHighARM(SB),NOSPLIT,$12-40
    MOVW dst+0(FP),R0
    MOVW stack+16(FP),R1
    MOVW blocks+20(FP),R14
    MOVW $0,R4
    MOVW R4,prior-4(SP)
    MOVW R4,mask-8(SP)
    MOVM.IA (R1),[R6,R7]
    B ovgroup
ovnext:
    SUB.S $1,R14
    BEQ ovret
    MOVW prior-4(SP),R3
    AND $15,R3,R4
    MOVW a+28(FP),R5
    CMP R4,R5
    MOVW $0,R5
    MOVW.EQ R3>>4,R5
    MOVW $1,R6
    MOVW mask-8(SP),R7
    ADD R6<<R5,R7
    MOVW R7,mask-8(SP)
    RSB $0,R7,R6
    AND R7,R6
    CLZ R6,R6
    RSB $31,R6,R6
    ADD $1,R4
    ADD R5,R4
    SUB R6,R4
    ORR R6<<4,R4,R3
    MOVW R3,prior-4(SP)
    ADD R4<<3,R1,R2
    MOVW R4,level-12(SP)
    MOVW p+24(FP),R5
    ADD R6,R5
    MOVW b+8(FP),R6
    MOVW R5<<2(R6),R5
    SHELFHALF
    MOVW pivot+36(FP),R4
    MOVM.IA (R4),[R8,R9]
    WORD $0xe6155f78
    WORD $0xe6177f79
    MOVW -8(R2),R6
    MOVW -4(R2),R4
    WORD $0xe6166f15
    WORD $0xe6147f17
    MOVM.IA [R6,R7],(R2)
    MOVW level-12(SP),R4
ovgroup:
    MOVW high+12(FP),R3
    MOVW R4<<2(R3),R3
    CMP $0,R3
    BEQ ovnext
    MOVW w+4(FP),R2
    MOVW R3<<19,R4
    ADD R4>>16,R2
    MOVW R3>>25,R5
    MOVW R3<<7,R3
    MOVW R3>>20,R3
    TST $1,R5
    BNE ovsub
    WORD $0xe6bf8076
    MOVW R6->16,R9
    WORD $0xe6bfb077
    MOVW R7->16,R12
    SUB.S $4,R3
    BLT ovtail
ovfour:
    SHELFADD
    SHELFADD
    SHELFADD
    SHELFADD
    SUB.S $4,R3
    BGE ovfour
ovtail:
    ADD.S $4,R3
    BEQ ovnext
ovone:
    SHELFADD
    SUB.S $1,R3
    BNE ovone
    B ovnext
ovsub:
    MOVW total+32(FP),R4
    MOVM.IA (R4),[R8,R9]
    WORD $0xe6188f16 // SADD16 R8,R8,R6
    WORD $0xe6199f17
    ADD R3<<3,R2
ovback:
    MOVM.DB.W (R2),[R5,R7]
    SHELFSUB
    SUB.S $1,R3
    BNE ovback
    B ovnext
ovret:
    RET
