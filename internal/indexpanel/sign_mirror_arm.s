//go:build arm.6 && !purego && (!armprobe || (signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "trit_signs_table.h"

// Each table starts at minus the sum of all eight rows. Only the
// first seven change during this Gray traversal. Fixed sign on bit 7.
#define HALF_LOW LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); EXTRA(28); NEGATE; G128
// SADD16.EQ / SSUB16.NE R6:R7 into R8:R9; neither changes NZCV.
#define LANE_SIGN \
 WORD $0x06188f16; WORD $0x06199f17; WORD $0x16188f76; WORD $0x16199f77
#define TA WORD $0xe18260d4
#define TB5 WORD $0xe18560d4
#define TB14 WORD $0xe18e60d4
#define UPPER_HALF WORD $0xe18b60d4
#define HEAD MOVW.P 4(R1),R3; MOVW $0,R8; MOVW $0,R9
#define MID MOVW.P 4(R1),R3; MOVM.IA (R0),[R8,R9]
#define LAST MOVW.P 4(R1),R3; MOVM.IA.W (R0),[R8,R9]
#define IDX_C AND R3>>13,R12,R4
#define IDX_D AND R3>>21,R12,R4
#define TEST_C TST $0x00800000,R3
#define TEST_D TST $0x80000000,R3
#define UP ADD $1024,R11
#define DOWN SUB $1024,R11
#define TAKE(read,second,i,j,si,sj,move) \
 read; AND R3<<3,R12,R4; TA; TST $0x80,R3; AND R3>>5,R12,R4; LANE_SIGN; \
 second; TST $0x8000,R3; i; LANE_SIGN; \
 UPPER_HALF; si; move; j; LANE_SIGN; UPPER_HALF; sj; LANE_SIGN
#define FORWARD(read,second) TAKE(read,second,IDX_C,IDX_D,TEST_C,TEST_D,UP)
#define REVERSE(read,second) TAKE(read,second,IDX_D,IDX_C,TEST_D,TEST_C,DOWN)

TEXT ·signMirrorARM(SB),NOSPLIT,$16-20
    MOVW a+4(FP),R1
    MOVW R1,nextA-4(SP)
    MOVW b+8(FP),R1
    MOVW $0,R3
stage:
    MOVW R3,pass-8(SP)
    MOVW w+12(FP),R0
    ADD $4096,R0,R4
    MOVW R4,stop-12(SP)
build:
    HALF_LOW
    ADD $32,R1
    MOVW stop-12(SP),R4
    CMP R4,R0
    BNE build
    MOVW R1,nextB-16(SP)
    MOVW nextA-4(SP),R1
    MOVW dst+0(FP),R0
    MOVW m+16(FP),R14
    ADD R14<<3,R0
    MOVW w+12(FP),R2
    ADD $1024,R2,R5
    ADD $2048,R2,R11
    MOVW $1016,R12
    MOVW pass-8(SP),R3
    AND $3,R14,R4
    TST $1,R4
    ADD.NE $1024,R11
    ADD $3,R14
    BIC $3,R14
    CMP $0,R3
    BEQ first
    CMP $3,R3
    BEQ wide
    B middle

advance:
    MOVW R1,nextA-4(SP)
    MOVW nextB-16(SP),R1
    MOVW pass-8(SP),R3
    ADD $1,R3
    B stage
first:
    CMP $1,R4
    BEQ first1
    CMP $2,R4
    BEQ first2
    CMP $3,R4
    BEQ first3
firstLoop:
    FORWARD(HEAD,TB5)
    STORE
first3:
    REVERSE(HEAD,TB5)
    STORE
first2:
    FORWARD(HEAD,TB5)
    STORE
first1:
    REVERSE(HEAD,TB5)
    STORE
    SUB.S $4,R14
    BNE firstLoop
    B advance

middle:
    CMP $1,R4
    BEQ middle1
    CMP $2,R4
    BEQ middle2
    CMP $3,R4
    BEQ middle3
middleLoop:
    FORWARD(MID,TB5)
    STORE
middle3:
    REVERSE(MID,TB5)
    STORE
middle2:
    FORWARD(MID,TB5)
    STORE
middle1:
    REVERSE(MID,TB5)
    STORE
    SUB.S $4,R14
    BNE middleLoop
    B advance

wide:
    MOVW R5,R14
    MOVW dst+0(FP),R5
    CMP $1,R4
    BEQ wide1
    CMP $2,R4
    BEQ wide2
    CMP $3,R4
    BEQ wide3
wideLoop:
    FORWARD(LAST,TB14)
    EMIT
wide3:
    REVERSE(LAST,TB14)
    EMIT
wide2:
    FORWARD(LAST,TB14)
    EMIT
wide1:
    REVERSE(LAST,TB14)
    EMIT
    CMP R0,R5
    BNE wideLoop
    RET
