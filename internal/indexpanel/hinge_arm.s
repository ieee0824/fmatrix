//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && !purego

#include "textflag.h"

// R2 always points to the first zero, R3 to the current zero.
// All LDRD arguments are 8-byte aligned. Left and right lookup are
// fixed in the program; even a missing group simply reads its zero.
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define FIRST WORD $0xe10280d5
#define LEFT WORD $0xe10360d5; SUM
#define RIGHT WORD $0xe18360d5; SUM
#define NEXT ADD R12,R3

#define PACK0 MOVW.P 4(R1),R4; AND R4<<3,R11,R5
#define PACK1 AND R4>>5,R11,R5
#define PACK2 AND R4>>13,R11,R5
#define PACK3 AND R4>>21,R11,R5
#define PAIR2 NEXT; PACK2; LEFT; PACK3; RIGHT
#define HEAD PACK0; FIRST; PACK1; RIGHT; PAIR2
#define STEP NEXT; PACK0; LEFT; PACK1; RIGHT; PAIR2

#define RAW MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define BYTEPAIR NEXT; RAW; LEFT; RAW; RIGHT
#define FINISH(label) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14; BNE label; RET

TEXT ·hingeReadARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW base+8(FP),R2
    MOVW m+12(FP),R14
    MOVW stepB+16(FP),R12
    MOVW kind+20(FP),R4
    MOVW $2040,R11
    CMP $0,R4
    BEQ onebyte
    CMP $8,R4
    BEQ eight
sixteen:
    MOVW R2,R3
    HEAD
    STEP
    STEP
    STEP
    FINISH(sixteen)
eight:
    MOVW R2,R3
    HEAD
    STEP
    FINISH(eight)
onebyte:
    MOVW R2,R3
    RAW
    FIRST
    RAW
    RIGHT
    BYTEPAIR
    BYTEPAIR
    BYTEPAIR
    BYTEPAIR
    BYTEPAIR
    BYTEPAIR
    BYTEPAIR
    FINISH(onebyte)
