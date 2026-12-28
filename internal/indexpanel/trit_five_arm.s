//go:build arm.6 && !purego && (!armprobe || fiveprobe)

#include "textflag.h"

// The Gray path visits a 27-entry inner path forward then backward,
// surrounded by the two-trit outer path. Keep three inputs expanded in
// R2:R3, R4:R5, R6:R7. Alternate outputs U=(R1,R8), V=(R9,R11).
// The two rare inputs R12,R14 are raw bytes until the outer transition.
#define SAVE MOVM.IA.W [R1,R8,R9,R11],(R0)
#define UP(x) WORD $(0xe6191f10+(x)); WORD $(0xe61b8f11+(x))
#define UM(x) WORD $(0xe6191f70+(x)); WORD $(0xe61b8f71+(x))
#define VP(x) WORD $(0xe6119f10+(x)); WORD $(0xe618bf11+(x)); SAVE
#define VM(x) WORD $(0xe6119f70+(x)); WORD $(0xe618bf71+(x)); SAVE

// SXTAB16 for the five positive outer transitions. On subtraction,
// expand into the unused result registers *before* subtracting -128.
#define HIGH_P(x) WORD $(0xe6819070+(x)); WORD $(0xe688b470+(x)); SAVE
#define HIGH_M(x) WORD $(0xe68f9070+(x)); WORD $(0xe68fb470+(x)); WORD $0xe6119f79; WORD $0xe618bf7b; SAVE
#define HIGH_UP(x) WORD $(0xe6891070+(x)); WORD $(0xe68b8470+(x))
#define HIGH_UM(x) WORD $(0xe68f1070+(x)); WORD $(0xe68f8470+(x)); WORD $0xe6191f71; WORD $0xe61b8f78
#define FORWARD \
    VM(4); UM(6); VP(4); UP(4); VP(6); UP(6); \
    VM(4); UM(4); VM(2); UM(2); VM(6); UM(6); \
    VP(2); UP(6); VP(4); UM(6); VM(2); UP(6); \
    VP(6); UP(2); VP(4); UM(2); VM(6); UM(6); \
    VP(2); UP(6)
#define REVERSE \
    UM(6); VM(2); UP(6); VP(6); UP(2); VM(4); \
    UM(2); VM(6); UM(6); VP(2); UP(6); VM(4); \
    UM(6); VM(2); UP(6); VP(6); UP(2); VP(2); \
    UP(4); VP(4); UM(6); VM(6); UM(4); VM(4); \
    UP(6); VP(4)

#define GRAY5 \
    FORWARD; HIGH_P(12); REVERSE; HIGH_UM(14); FORWARD; HIGH_M(12); \
    REVERSE; HIGH_UM(12); FORWARD; HIGH_P(14); REVERSE; HIGH_UP(14); \
    FORWARD; HIGH_P(12); REVERSE; HIGH_UP(12); FORWARD; MOVM.IA.W [R1,R8],(R0)

// In row loops R0 points to the dense eight-byte partial sums in the
// upper half of dst, R1 reads this pass, R2 is the first table. R11
// equals 255*8. The second table, when present, starts at R12=R2+1944.
#define SUM45 WORD $0xe6144f18; WORD $0xe6155f19
#define SUM67 WORD $0xe6166f18; WORD $0xe6177f19
#define LOAD4 MOVM.IA (R0),[R4-R7]
#define STORE4 MOVM.IA.W [R4-R7],(R0)
#define FIRST4 \
    MOVW.P 4(R1),R3; AND R3<<3,R11,R12; WORD $0xe18240dc; \
    AND R3>>5,R11,R12; WORD $0xe18260dc; STORE4; \
    AND R3>>13,R11,R12; WORD $0xe18240dc; \
    AND R3>>21,R11,R12; WORD $0xe18260dc; STORE4
#define ONE4 \
    MOVW.P 4(R1),R3; AND R3<<3,R11,R12; LOAD4; WORD $0xe18280dc; \
    AND R3>>5,R11,R12; SUM45; WORD $0xe18280dc; \
    AND R3>>13,R11,R12; SUM67; STORE4; WORD $0xe18280dc; LOAD4; \
    AND R3>>21,R11,R12; SUM45; WORD $0xe18280dc; SUM67; STORE4
#define FIRST2 \
    MOVW.P 4(R1),R3; AND R3<<3,R11,R14; WORD $0xe18240de; \
    AND R3>>5,R11,R14; WORD $0xe18c80de; AND R3>>13,R11,R14; SUM45; \
    WORD $0xe18260de; AND R3>>21,R11,R14; WORD $0xe18c80de; SUM67; STORE4
#define TWO2 \
    MOVW.P 4(R1),R3; AND R3<<3,R11,R14; LOAD4; WORD $0xe18280de; \
    AND R3>>5,R11,R14; SUM45; WORD $0xe18c80de; \
    AND R3>>13,R11,R14; SUM45; WORD $0xe18280de; \
    AND R3>>21,R11,R14; SUM67; WORD $0xe18c80de; SUM67; STORE4

#define SECOND ADD $1920,R2,R12; ADD $24,R12
#define SAVE2 MOVM.IA.W [R4,R5],(R0); SUB.S $1,R14
#define SUM89 WORD $0xe6188f16; WORD $0xe6199f17
#define OUTPUT \
    WORD $0xe6bf6078; WORD $0xe6bf7079; MOVW R8->16,R8; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R14); SUB.S $1,R5

TEXT ·tritFiveARM(SB),NOSPLIT,$36-24
    MOVW b+8(FP),R1
    ADD $500,R1,R4
    MOVW R4,lastB-8(SP)
    MOVW m+16(FP),R4
    MOVW dst+0(FP),R0
    ADD R4<<3,R0
    MOVW R0,saved-4(SP)
    BIC $7,R4
    MOVW R4,bulk-12(SP)
    ADD R4<<3,R0,R5
    MOVW R5,limit-16(SP)
    MOVW a+4(FP),R3
    MOVW R3,main-20(SP)
    ADD R4<<4,R3,R5
    ADD R4<<3,R5
    MOVW banks+20(FP),R6
    CMP $1,R6
    ADD.EQ R4,R5
    MOVW R5,tail-28(SP)

stage:
    MOVW w+12(FP),R0
    MOVW banks+20(FP),R3
    ADD R3<<4,R1,R4
    ADD R3<<2,R4
    MOVW R4,stopB-36(SP)
    MOVW R1,beginB-32(SP)
group:
    MOVW lastB-8(SP),R11
    CMP R11,R1
    BEQ shortTable
    MOVM.IA.W (R1),[R2,R4,R6,R12,R14]
    MOVW R1,nextB-24(SP)
    WORD $0xe68f3472
    WORD $0xe68f5474
    WORD $0xe68f7476
    WORD $0xe68f2072
    WORD $0xe68f4074
    WORD $0xe68f6076
    MOVW R2,R1
    MOVW R3,R8
    GRAY5
    MOVW nextB-24(SP),R1
    MOVW stopB-36(SP),R3
    CMP R3,R1
    BNE group

    MOVW saved-4(SP),R0
    MOVW main-20(SP),R1
    MOVW w+12(FP),R2
    MOVW $2048,R11
    SUB $8,R11
    MOVW bulk-12(SP),R14
    CMP $0,R14
    BEQ tails
    MOVW banks+20(FP),R6
    CMP $1,R6
    BEQ single
    SECOND
    MOVW beginB-32(SP),R3
    MOVW b+8(FP),R4
    CMP R4,R3
    BNE two
twoFirst:
    FIRST2; FIRST2; FIRST2; FIRST2
    MOVW limit-16(SP),R14
    CMP R14,R0
    BNE twoFirst
    B tails
two:
    TWO2; TWO2; TWO2; TWO2
    MOVW limit-16(SP),R14
    CMP R14,R0
    BNE two
    B tails
single:
    MOVW beginB-32(SP),R3
    MOVW b+8(FP),R4
    CMP R4,R3
    BNE one
oneFirst:
    FIRST4; FIRST4
    SUB.S $8,R14
    BNE oneFirst
    B tails
one:
    ONE4; ONE4
    SUB.S $8,R14
    BNE one

tails:
    MOVW R1,main-20(SP)
    MOVW tail-28(SP),R1
    MOVW m+16(FP),R14
    AND.S $7,R14
    BEQ advance
    MOVW banks+20(FP),R6
    CMP $1,R6
    BEQ singleTail
    SECOND
    MOVW beginB-32(SP),R3
    MOVW b+8(FP),R4
    CMP R4,R3
    BNE twoTail
twoTailFirst:
    MOVHU.P 2(R1),R3
    AND R3<<3,R11,R6
    AND R3>>5,R11,R7
    WORD $0xe18240d6
    WORD $0xe18c80d7
    SUM45
    SAVE2
    BNE twoTailFirst
    B advance
twoTail:
    MOVHU.P 2(R1),R3
    AND R3<<3,R11,R6
    AND R3>>5,R11,R7
    WORD $0xe18280d6
    MOVM.IA (R0),[R4,R5]
    SUM45
    WORD $0xe18c80d7
    SUM45
    SAVE2
    BNE twoTail
    B advance
singleTail:
    MOVW beginB-32(SP),R3
    MOVW b+8(FP),R4
    CMP R4,R3
    BNE oneTail
oneTailFirst:
    MOVBU.P 1(R1),R3
    MOVW R3<<3,R12
    WORD $0xe18240dc
    SAVE2
    BNE oneTailFirst
    B advance
oneTail:
    MOVBU.P 1(R1),R3
    MOVW R3<<3,R12
    WORD $0xe18280dc
    MOVM.IA (R0),[R4,R5]
    SUM45
    SAVE2
    BNE oneTail
advance:
    MOVW R1,tail-28(SP)
    MOVW stopB-36(SP),R1
    B stage

shortTable:
    // Group 25 has only 3 columns. After loading them, the input
    // pointer is no longer needed. Store three adjacent slots at once.
    MOVM.IA (R1),[R7,R9,R12]
    WORD $0xe68f8477
    WORD $0xe68fb479
    WORD $0xe68fe47c
    WORD $0xe68f7077
    WORD $0xe68f9079
    WORD $0xe68fc07c
    MOVW R7,R1
    MOVW R8,R2
    WORD $0xe6113f79; WORD $0xe6124f7b
    WORD $0xe6135f7c; WORD $0xe6146f7e
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f19; WORD $0xe6162f1b
    WORD $0xe6113f19; WORD $0xe6124f1b
    WORD $0xe6135f1c; WORD $0xe6146f1e
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f1c; WORD $0xe6162f1e
    WORD $0xe6113f79; WORD $0xe6124f7b
    WORD $0xe6135f79; WORD $0xe6146f7b
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f77; WORD $0xe6162f78
    WORD $0xe6113f77; WORD $0xe6124f78
    WORD $0xe6135f7c; WORD $0xe6146f7e
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f7c; WORD $0xe6162f7e
    WORD $0xe6113f17; WORD $0xe6124f18
    WORD $0xe6135f1c; WORD $0xe6146f1e
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f19; WORD $0xe6162f1b
    WORD $0xe6113f7c; WORD $0xe6124f7e
    WORD $0xe6135f77; WORD $0xe6146f78
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f1c; WORD $0xe6162f1e
    WORD $0xe6113f1c; WORD $0xe6124f1e
    WORD $0xe6135f17; WORD $0xe6146f18
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f19; WORD $0xe6162f1b
    WORD $0xe6113f77; WORD $0xe6124f78
    WORD $0xe6135f7c; WORD $0xe6146f7e
    MOVM.IA.W [R1-R6],(R0)
    WORD $0xe6151f7c; WORD $0xe6162f7e
    WORD $0xe6113f17; WORD $0xe6124f18
    WORD $0xe6135f1c; WORD $0xe6146f1e
    MOVM.IA.W [R1-R6],(R0)

    MOVW dst+0(FP),R14
    MOVW saved-4(SP),R0
    MOVW tail-28(SP),R1
    MOVW w+12(FP),R2
    MOVW m+16(FP),R5
    MOVW banks+20(FP),R4
    CMP $1,R4
    BNE lastTwo
lastOne:
    MOVBU.P 1(R1),R3
    MOVW R3<<3,R4
    WORD $0xe18260d4
    MOVM.IA.W (R0),[R8,R9]
    SUM89
    OUTPUT
    BNE lastOne
    RET
lastTwo:
    SECOND
    MOVW $2048,R11
    SUB $8,R11
lastPair:
    MOVHU.P 2(R1),R3
    AND R3<<3,R11,R4
    AND R3>>5,R11,R3
    WORD $0xe18260d4
    MOVM.IA.W (R0),[R8,R9]
    SUM89
    WORD $0xe18c60d3
    SUM89
    OUTPUT
    BNE lastPair
    RET
