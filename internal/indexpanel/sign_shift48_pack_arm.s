//go:build arm.6 && !purego && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "textflag.h"
#include "sign_lanes_take.h"

// Four 24-bit parts of the first 96 signs. The upper bytes in
// R11, R6 and R12 do not enter the six-bit Gray inverses.
#define FOLD(n,mask) \
    MOVW $mask,R7; \
    AND R11>>n,R7,R5; EOR R5,R11; \
    AND R6>>n,R7,R5; EOR R5,R6; \
    AND R12>>n,R7,R5; EOR R5,R12; \
    AND R14>>n,R7,R5; EOR R5,R14

TEXT ·signShift48PackARM(SB),NOSPLIT,$4-16
    MOVW dst+0(FP),R0
    MOVW a+4(FP),R1
    MOVW m+8(FP),R2
    ADD R2<<7,R1,R6
    MOVW R6,limit-4(SP)
    ADD R2<<3,R0,R6
    ADD R2<<2,R6,R2
    MOVW $0,R3
    MOVW $0x01010101,R4
    MOVW $0x00aa00aa,R8
    MOVW $0x0000cccc,R9
rows:
    TAKE; MOVW R5,R11
    TAKE; MOVW R5,R12
    TAKE; MOVW R5,R14
    TAKE
    // Tail plane: two groups of seven and three of six.
    MOVW $0x7df7dfbf,R6; AND R5>>1,R6; EOR R6,R5
    MOVW $0x3cf3cf9f,R6; AND R5>>2,R6; EOR R6,R5
    MOVW $0x0c30c387,R6; AND R5>>4,R6; EOR R6,R5
    MOVW $0xfc0fc07f,R6; EOR R6,R5
    MOVW.P R5,4(R2)
    MOVW R11>>24,R6; ORR R12<<8,R6
    MOVW R12>>16,R12; ORR R14<<16,R12
    MOVW R14>>8,R14
    FOLD(1,0x007df7df)
    FOLD(2,0x003cf3cf)
    FOLD(4,0x000c30c3)
    MOVW $0x0003f03f,R7
    EOR R7,R11; EOR R7,R6; EOR R7,R12; EOR R7,R14
    BIC $0xff000000,R11
    BIC $0xff000000,R6
    BIC $0xff000000,R12
    MOVW R6>>8,R7
    MOVW R14>>8,R5; ORR R5<<16,R7
    ORR R6<<24,R11
    ORR R14<<24,R12
    MOVW R11@>29,R11
    MOVW R12@>29,R12
    MOVW R7,8(R0)
    MOVW R12,4(R0)
    MOVW.P R11,12(R0)
    MOVW limit-4(SP),R6
    CMP R6,R1
    BNE rows
    BIC R4<<1,R3
    MOVW R3,ret+12(FP)
    RET
