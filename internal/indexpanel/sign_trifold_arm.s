//go:build arm.6 && !purego && (!armprobe || (trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "trit_signs_table.h"

// Three pairs have a common endpoint. Accumulate the translations
// of their starting sums into the last, independent 64-entry table.
#define INIT6 LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
#define INIT7 LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); NEGATE
#define CENTER(a,b) \
    SUB16(14,8,11); MOVW R14,a(SP); SUB16(14,9,12); MOVW R14,b(SP); \
    SUB $8,R0; MOVW R11,R8; MOVW R12,R9
#define FIX(a,b) \
    MOVW a(SP),R11; MOVW b(SP),R12; ADD16(8,8,11); ADD16(9,9,12)

// Negative LDRD for A, D and F. Positive for B, E, G and C.
// The first two sweeps use R5 for D/E. The last uses R14 instead.
#define FST WORD $0xe10280d4
#define AM WORD $0xe10260d4
#define BC WORD $0xe18260d4
#define D5 WORD $0xe10560d4
#define E5 WORD $0xe18560d4
#define D14 WORD $0xe10e60d4
#define E14 WORD $0xe18e60d4
#define LF WORD $0xe10c60d4
#define LG WORD $0xe18c60d4
#define EMPTY
#define CT MOVM.IA (R0),[R8,R9]
#define FINAL MOVM.IA.W (R0),[R8,R9]
#define B0 MOVW -4(R1),R4
#define B1 MOVW -8(R1),R4; MOVW R4>>11,R4
#define B2 MOVW -12(R1),R4; MOVW R4>>22,R4
#define DEC SUB.S $4,R14
#define END CMP R0,R5
// The seven-bit rank is at bit 3 so that the immediate mask is
// legal. R11 holds 63*8, R12 remains available for the third base.
#define PRIVATE(first,init,plus,down,up,load,finish) \
    MOVW.P 16(R1),R3; init; AND $1016,R3,R4; first; AND R3>>7,R11,R4; plus; \
    BC; AND R3>>13,R11,R4; PLUS; down; AND R3>>19,R11,R4; PLUS; \
    up; AND R3@>25,R11,R4; PLUS; LF; load; AND $4,R3; PLUS; \
    ORR R4<<3,R3; AND R3<<1,R11,R4; LG; AND R3>>5,R11,R4; ORR $512,R4; PLUS; \
    BC; finish; PLUS; STORE
#define FINISH \
    MOVW.P 16(R1),R3; FINAL; AND R3,R11,R4; AM; AND R3>>6,R11,R4; PLUS; \
    BC; AND R3>>12,R11,R4; PLUS; D14; AND R3>>18,R11,R4; PLUS; \
    E14; AND R3@>24,R11,R4; PLUS; LF; B2; AND $6,R3; PLUS; \
    ORR R4<<3,R3; AND R3<<2,R11,R4; LG; AND R3>>4,R11,R4; ORR $512,R4; PLUS; \
    BC; PLUS; EMIT

TEXT ·signTrifoldARM(SB),NOSPLIT,$32-20
    MOVW b+8(FP),R1
    MOVW $0,R3
build:
    MOVW R3,phase-4(SP)
    MOVW w+12(FP),R0
    CMP $2,R3
    BEQ shortA
    INIT7; G128
    ADD $28,R1
    B buildB
shortA:
    INIT6; G64
    ADD $24,R1
buildB:
    INIT6; CENTER(xa-12,xb-16); G64
    ADD $24,R1
    ADD $512,R0
    INIT6; G64
    ADD $24,R1
    INIT6; CENTER(ya-20,yb-24); G64
    ADD $24,R1
    INIT6; G64
    ADD $24,R1
    INIT6; CENTER(za-28,zb-32); G64
    ADD $24,R1
    SUB $2544,R0
    INIT6; FIX(xa-12,xb-16); FIX(ya-20,yb-24); FIX(za-28,zb-32); G64
    ADD $24,R1
    MOVW R1,next-8(SP)
    MOVW phase-4(SP),R3
    MOVW a+4(FP),R1
    ADD R3<<2,R1
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R14
    ADD R14<<3,R5,R0
    AND $3,R14,R4
    MOVW w+12(FP),R2
    CMP $2,R3
    BEQ last
    ADD $1016,R2
    ADD $2544,R2,R12
    ADD $1024,R2,R5
    ADD $504,R5
    MOVW $504,R11
    ADD $3,R14
    BIC $3,R14
    CMP $0,R3
    BNE middle
opening:
    CMP $1,R4
    BEQ opening1
    CMP $2,R4
    BEQ opening2
    CMP $3,R4
    BEQ opening3
opening4:
    PRIVATE(FST,EMPTY,EMPTY,D5,E5,B0,EMPTY)
opening3:
    PRIVATE(FST,EMPTY,EMPTY,D5,E5,B0,EMPTY)
opening2:
    PRIVATE(FST,EMPTY,EMPTY,D5,E5,B0,EMPTY)
opening1:
    PRIVATE(FST,EMPTY,EMPTY,D5,E5,B0,DEC)
    BNE opening4
    MOVW next-8(SP),R1
    MOVW $1,R3
    B build
middle:
    CMP $1,R4
    BEQ middle1
    CMP $2,R4
    BEQ middle2
    CMP $3,R4
    BEQ middle3
middle4:
    PRIVATE(AM,CT,PLUS,D5,E5,B1,EMPTY)
middle3:
    PRIVATE(AM,CT,PLUS,D5,E5,B1,EMPTY)
middle2:
    PRIVATE(AM,CT,PLUS,D5,E5,B1,EMPTY)
middle1:
    PRIVATE(AM,CT,PLUS,D5,E5,B1,DEC)
    BNE middle4
    MOVW next-8(SP),R1
    MOVW $2,R3
    B build
last:
    ADD $504,R2
    ADD $2544,R2,R12
    ADD $1024,R2,R14
    ADD $504,R14
    MOVW $504,R11
    CMP $1,R4
    BEQ last1
    CMP $2,R4
    BEQ last2
    CMP $3,R4
    BEQ last3
last4:
    FINISH
last3:
    FINISH
last2:
    FINISH
last1:
    FINISH
    END
    BNE last4
    RET
