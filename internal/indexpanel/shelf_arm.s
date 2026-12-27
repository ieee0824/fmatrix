//go:build arm.6 && !purego && (!armprobe || shelfprobe)

#include "textflag.h"

#include "shelf_macros_arm.h"

// R0 dst, R1 optional tape pointer, R14 remaining high masks. Do
// not use R10 (g). The high value is packed in R6/R7 at group entry.
TEXT ·shelfHighARM(SB),NOSPLIT,$12-36
    MOVW dst+0(FP),R0
    MOVW tape+16(FP),R1
    MOVW blocks+20(FP),R14
    MOVW $0,R4
    MOVW R4,prior-4(SP)
    MOVW R4,mask-8(SP)
    MOVW R4,R6
    MOVW R4,R7
    CMP $0,R1
    ADD.NE $1,R1
    B shgroup
shnext:
    SUB.S $1,R14
    BEQ shret
    CMP $0,R1
    BNE shtape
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
    B shpush
shtape:
    MOVBU.P 1(R1),R3
    AND $15,R3,R4
    MOVW R3>>4,R6
shpush:
    MOVW w+4(FP),R2
    ADD R4<<3,R2
    MOVW R4,level-12(SP)
    MOVW p+24(FP),R5
    ADD R6,R5
    MOVW b+8(FP),R6
    MOVW R5<<2(R6),R5
    SHELFHALF
    MOVW -8(R2),R6
    MOVW -4(R2),R4
    WORD $0xe6166f15
    WORD $0xe6147f17
    MOVM.IA [R6,R7],(R2)
    MOVW level-12(SP),R4
shgroup:
    MOVW high+12(FP),R3
    MOVW R4<<2(R3),R3
    MOVW w+4(FP),R2
    MOVW R3<<19,R4
    ADD R4>>16,R2
    MOVW R3>>24,R5
    MOVW R3<<8,R3
    MOVW R3>>21,R3
    TST $1,R5
    BNE shsub
    TST $2,R5
    BNE shsingle
    WORD $0xe6bf8076
    MOVW R6->16,R9
    WORD $0xe6bfb077
    MOVW R7->16,R12
    SUB.S $4,R3
    BLT shtail
shfour:
    SHELFADD
    SHELFADD
    SHELFADD
    SHELFADD
    SUB.S $4,R3
    BGE shfour
shtail:
    ADD.S $4,R3
    BEQ shnext
shone:
    SHELFADD
    SUB.S $1,R3
    BNE shone
    B shnext
shsub:
    MOVW total+32(FP),R4
    MOVM.IA (R4),[R8,R9]
    WORD $0xe6188f16 // SADD16 R8,R8,R6
    WORD $0xe6199f17
    TST $2,R5
    BNE shsingleback
    ADD R3<<3,R2
shback:
    MOVM.DB.W (R2),[R5,R7]
    SHELFSUB
    SUB.S $1,R3
    BNE shback
    B shnext
shsingle:
    MOVW b+8(FP),R2
    MOVW R6,R8
    MOVW R7,R9
shraw:
    MOVW.P 4(R2),R5
    SHELFHALF
    WORD $0xe6185f15
    WORD $0xe6197f17
    SHELFSTORE
    SUB.S $1,R3
    BNE shraw
    B shnext
shsingleback:
    MOVW b+8(FP),R2
    ADD R3<<2,R2
shrawback:
    MOVW.W -4(R2),R5
    SHELFHALF
    SHELFSUB
    SUB.S $1,R3
    BNE shrawback
    B shnext
shret:
    RET
