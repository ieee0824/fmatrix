//go:build arm.6 && armprobe && tilesprobe && biasprobe && !purego

#include "textflag.h"

// A descriptor XORs the raw byte with the baseline while setting bits
// 8 and 9 to the shape. The top four bits of the lookup give the count.
// Keep two consecutive symbols in flight during the sizing pass.
#define LENGTHS(off,next) \
    MOVBU.P 1(R0),R4; MOVW off(R1),R5; MOVBU.P 1(R0),R6; \
    EOR R4,R5; MOVW next(R1),R7; MOVW R5<<2(R2),R8; \
    EOR R6,R7; MOVW R7<<2(R2),R9; ADD R8>>28,R12; ADD R9>>28,R12

TEXT ·tilesCountARM(SB),NOSPLIT,$0-20
    MOVW rows+0(FP),R0
    MOVW desc+4(FP),R1
    MOVW codes+8(FP),R2
    MOVW m+12(FP),R3
    MOVW R3,R12
countRow:
    LENGTHS(0,8)
    LENGTHS(16,24)
    LENGTHS(32,40)
    LENGTHS(48,56)
    LENGTHS(64,72)
    LENGTHS(80,88)
    LENGTHS(96,104)
    LENGTHS(112,120)
    SUB.S $1,R3
    BNE countRow
    MOVW R12,ret+16(FP)
    RET

// No speculative writes at the end of the allocated stream. Each
// packed lookup holds at most four local IDs, the fourth at most 12.
#define EMIT(offset,base,skip) \
    MOVBU.P 1(R1),R5; MOVW offset(R2),R6; MOVW base(R2),R7; \
    EOR R5,R6; MOVW R6<<2(R3),R8; CMP $0,R8; BEQ skip; \
    MOVW R8>>28,R9; BIC $0xf0000000,R8; ADD R7,R8; \
    MOVB.P R8,1(R0); CMP $2,R9; MOVW R8>>8,R8; MOVB.GE.P R8,1(R0); \
    MOVW R8>>8,R8; MOVB.GT.P R8,1(R0); CMP $4,R9; \
    MOVW R8>>8,R8; MOVB.EQ.P R8,1(R0)

TEXT ·tilesEncodeARM(SB),NOSPLIT,$0-24
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW desc+8(FP),R2
    MOVW codes+12(FP),R3
    MOVW m+16(FP),R4
encodeRow:
    MOVW R0,R12
    ADD $1,R0
    EMIT(0,4,b1)
b1: EMIT(8,12,b2)
b2: EMIT(16,20,b3)
b3: EMIT(24,28,b4)
b4: EMIT(32,36,b5)
b5: EMIT(40,44,b6)
b6: EMIT(48,52,b7)
b7: EMIT(56,60,b8)
b8: EMIT(64,68,b9)
b9: EMIT(72,76,b10)
b10: EMIT(80,84,b11)
b11: EMIT(88,92,b12)
b12: EMIT(96,100,b13)
b13: EMIT(104,108,b14)
b14: EMIT(112,116,b15)
b15: EMIT(120,124,finish)
finish:
    SUB R12,R0,R5
    SUB $1,R5
    MOVB R5,(R12)
    SUB.S $1,R4
    BNE encodeRow
    MOVW dst+0(FP),R1
    SUB R1,R0,R0
    MOVW R0,ret+20(FP)
    RET
