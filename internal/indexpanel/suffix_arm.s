//go:build arm.6 && armprobe && suffixprobe && !purego

#include "textflag.h"

// src need not have any particular alignment. Read the absolute
// row as bytes. Only the naturally aligned table is read with LDRD.
#define ROW \
    MOVBU.P 1(R1),R5; MOVBU.P 1(R1),R6; MOVBU.P 1(R1),R7; MOVBU.P 1(R1),R8; \
    ORR R6<<8,R5; ORR R7<<16,R5; ORR R8<<24,R5
#define NEXT MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define FIRST NEXT; WORD $0xe18280d5
#define MORE NEXT; WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17
#define EXPAND \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define ADDOUT \
    MOVW 0(R12),R5; MOVW 4(R12),R11; ADD R5,R6; ADD R11,R7; \
    MOVW 8(R12),R5; MOVW 12(R12),R11; ADD R5,R8; ADD R11,R9; MOVM.IA [R6-R9],(R12)

TEXT ·suffixAsm(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R3
    MOVW op+16(FP),R4
    CMP $1,R4
    BLO replace
    BEQ plus
    CMP $2,R4
    BEQ firstgap
    ADD $2048,R2
bias:
    ROW
    AND $1,R5,R6
    MOVW R5>>1,R5
    ADD R5<<4,R0,R12
    RSB $2,R6,R5
    MOVW R5<<3,R5
    WORD $0xe18280d5
    EXPAND
    ADDOUT
    SUB.S $1,R3
    BNE bias
    RET
replace:
    ROW
    ADD R5<<4,R0,R12
    FIRST
    MORE
    MORE
    MORE
    MORE
    EXPAND
    MOVM.IA [R6-R9],(R12)
    SUB.S $1,R3
    BNE replace
    RET
plus:
    ROW
    ADD R5<<4,R0,R12
    FIRST
    MORE
    MORE
    EXPAND
    ADDOUT
    SUB.S $1,R3
    BNE plus
    RET
firstgap:
    SUB $16,R0,R12
gap:
    MOVBU.P 1(R1),R5
    CMP $0,R5
    BEQ skip
    ADD R5<<4,R12,R12
    FIRST
    MORE
    MORE
    EXPAND
    ADDOUT
advance:
    SUB.S $1,R3
    BNE gap
    RET
skip:
    ADD $4080,R12
    ADD $3,R1
    B advance
