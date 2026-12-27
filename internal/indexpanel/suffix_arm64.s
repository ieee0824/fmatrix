//go:build !armprobe && !purego

#include "textflag.h"

#define THREE \
    MOVBU 0(R1),R5; MOVBU 1(R1),R6; MOVBU 2(R1),R7; \
    FMOVD (R2)(R5<<3),F0; FMOVD (R2)(R6<<3),F1; FMOVD (R2)(R7<<3),F2; \
    VADD V1.H4,V0.H4,V0.H4; VADD V2.H4,V0.H4,V0.H4
#define ADDOUT \
    VSXTL V0.H4,V0.S4; VADD V4.S4,V0.S4,V0.S4; FMOVQ F0,(R12)
#define ABSROW \
    MOVWU.P 4(R1),R11; ADD R11<<4,R0,R12

TEXT ·suffixAsm(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD w+16(FP),R2
    MOVD n+24(FP),R3
    MOVD op+32(FP),R4
    CBZ R4,replace
    CMP $1,R4
    BEQ plus
    CMP $2,R4
    BEQ firstgap
    ADD $2064,R2,R2
bias:
    MOVWU.P 4(R1),R5
    AND $1,R5,R6
    LSR $1,R5,R5
    SUB R6<<3,R2,R7
    ADD R5<<4,R0,R12
    FMOVD (R7),F0
    FMOVQ (R12),F4
    ADDOUT
    SUBS $1,R3
    BNE bias
    RET
replace:
    ABSROW
    MOVBU 3(R1),R8
    MOVBU 4(R1),R9
    FMOVD (R2)(R8<<3),F3
    FMOVD (R2)(R9<<3),F4
    THREE
    VADD V4.H4,V3.H4,V3.H4
    VADD V3.H4,V0.H4,V0.H4
    VSXTL V0.H4,V0.S4
    FMOVQ F0,(R12)
    ADD $5,R1
    SUBS $1,R3
    BNE replace
    RET
plus:
    ABSROW
    FMOVQ (R12),F4
    THREE
    ADD $3,R1
    ADDOUT
    SUBS $1,R3
    BNE plus
    RET
firstgap:
    SUB $16,R0,R12
gap:
    MOVBU.P 1(R1),R11
    CBZ R11,skip
    ADD R11<<4,R12,R12
    FMOVQ (R12),F4
    THREE
    ADDOUT
advance:
    ADD $3,R1
    SUBS $1,R3
    BNE gap
    RET
skip:
    ADD $4080,R12
    B advance
