//go:build !armprobe && !purego

#include "textflag.h"

#define START \
    MOVBU 0(R1),R4; MOVBU 1(R1),R5; ADD R4<<4,R0,R12; FMOVQ (R12),F4
#define FINISH \
    VSXTL V0.H4,V0.S4; VADD V4.S4,V0.S4,V0.S4; FMOVQ F0,(R12); SUBS $1,R3

TEXT ·localOneAsm(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD b+16(FP),R2
    MOVD n+24(FP),R3
one:
    START
    FMOVS (R2)(R5<<2),F0
    ADD $2,R1
    VSXTL V0.B8,V0.H8
    FINISH
    BNE one
    RET

TEXT ·localManyAsm(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD w+16(FP),R2
    MOVD n+24(FP),R3
many:
    START
    MOVBU 2(R1),R6
    MOVBU 3(R1),R7
    FMOVD (R2)(R5<<3),F0
    FMOVD (R2)(R6<<3),F1
    FMOVD (R2)(R7<<3),F2
    ADD $4,R1
    VADD V1.H4,V0.H4,V0.H4
    VADD V2.H4,V0.H4,V0.H4
    FINISH
    BNE many
    RET
