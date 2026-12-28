//go:build arm.6 && armprobe && alternatingprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"

// SXTB16 and PKH form lanes (0,1) and (2,3). Prefixes and negations
// use independent 16-bit lanes. Every live table slot is written once.
#define READ MOVW.P 4(R2),R5; SHELFHALF
#define ACC WORD $0xe6188f15; WORD $0xe6199f17
#define NEG WORD $0xe61c4f78; WORD $0xe61c6f79; MOVM.IA.W [R4,R6],(R1)
#define SINGLE MOVM.IA.W [R5,R7],(R0)
#define COPY MOVM.IA.W [R5,R7],(R11)
#define MORE MOVM.IA.W [R8,R9],(R3)
#define SEED(extra) READ; SINGLE; extra; ACC; NEG; SUB $1,R14
#define FULL(extra) READ; SINGLE; extra; ACC; NEG; MORE; SUB.S $1,R14
#define FINAL(extra) READ; SINGLE; extra; ACC; MORE

TEXT ·altTableARM(SB),NOSPLIT,$4-20
    MOVW even+0(FP),R0
    MOVW odd+4(FP),R1
    MOVW b+8(FP),R2
    MOVW k+12(FP),R14
    MOVW mode+16(FP),R4
    MOVW $0,R8
    MOVW $0,R9
    MOVW $0,R12
    ADD R14<<3,R0,R3
    CMP $1,R4
    BEQ single
    CMP $2,R4
    BEQ runs
    CMP $3,R4
    BEQ split
    CMP $4,R4
    BEQ separate

// k>=4, P_1 is the first single, and only negatives 1..k-3 are needed.
    SEED(NOP)
    CMP $3,R14
    BEQ sharedTail
sharedLoop:
    FULL(NOP)
    CMP $3,R14
    BNE sharedLoop
sharedTail:
    FINAL(NOP)
    FINAL(NOP)
    FINAL(NOP)
    RET

separate:
    SUB R14<<3,R0,R11
    SEED(COPY)
    CMP $3,R14
    BEQ separateTail
separateLoop:
    FULL(COPY)
    CMP $3,R14
    BNE separateLoop
separateTail:
    FINAL(COPY)
    FINAL(COPY)
    FINAL(COPY)
    RET
split:
    READ
    SINGLE
    ACC
    SUB $1,R14
splitLoop:
    FINAL(NOP)
    SUB.S $1,R14
    BNE splitLoop
    RET
runs:
    MOVW R0,R3
    SUB $1,R14
runLoop:
    READ
    ACC
    NEG
    MORE
    SUB.S $1,R14
    BNE runLoop
    READ
    ACC
    MORE
    RET
single:
    READ
    SINGLE
    SUB.S $1,R14
    BNE single
    RET

#define ZERO MOVW $0,R8; MOVW $0,R9
#define OUTPUT \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0)
#define INDEX MOVBU.P 1(R1),R5; MOVW R5<<3,R5
#define EVEN INDEX; WORD $0xe18260d5
#define ODD INDEX; WORD $0xe18360d5
#define ADD4 WORD $0xe6188f16; WORD $0xe6199f17
#define SUB4 WORD $0xe6188f76; WORD $0xe6199f77

// No sign bit or run-length test. Each pass consumes two one-byte
// selectors in order. A final unpaired access always uses the even base.
TEXT ·altDualARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW even+8(FP),R2
    MOVW odd+12(FP),R3
    MOVW m+16(FP),R12
dualRow:
    MOVBU.P 1(R1),R4
    ZERO
    SUB.S $2,R4
    BLT dualTail
dualPair:
    EVEN
    ADD4
    ODD
    ADD4
    SUB.S $2,R4
    BGE dualPair
dualTail:
    TST $1,R4
    BEQ dualDone
    EVEN
    ADD4
dualDone:
    OUTPUT
    SUB.S $1,R12
    BNE dualRow
    RET

// Same number of terms, two count bytes, same unrolling. Negative
// prefix entries are never materialized in this control.
TEXT ·altSplitARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW table+8(FP),R2
    MOVW m+12(FP),R12
splitRow:
    MOVBU.P 1(R1),R4
    MOVBU.P 1(R1),R3
    ZERO
    SUB.S $2,R4
    BLT plusTail
plusPair:
    EVEN
    ADD4
    EVEN
    ADD4
    SUB.S $2,R4
    BGE plusPair
plusTail:
    TST $1,R4
    BEQ startMinus
    EVEN
    ADD4
startMinus:
    SUB.S $2,R3
    BLT minusTail
minusPair:
    EVEN
    SUB4
    EVEN
    SUB4
    SUB.S $2,R3
    BGE minusPair
minusTail:
    TST $1,R3
    BEQ splitDone
    EVEN
    SUB4
splitDone:
    OUTPUT
    SUB.S $1,R12
    BNE splitRow
    RET

// Same inner operations as indexRows. Read one degree byte per row.
#define DIRECT MOVBU.P 1(R2),R11; WORD $0xe791b10b; WORD $0xe688807b; WORD $0xe689947b

TEXT ·altListARM(SB),NOSPLIT,$0-16
    MOVW dst+0(FP),R0
    MOVW b+4(FP),R1
    MOVW src+8(FP),R2
    MOVW m+12(FP),R3
listRow:
    MOVBU.P 1(R2),R4
    ZERO
    SUB.S $4,R4
    BLT listTail
listFour:
    DIRECT
    DIRECT
    DIRECT
    DIRECT
    SUB.S $4,R4
    BGE listFour
listTail:
    ADD.S $4,R4
    BEQ listDone
listOne:
    DIRECT
    SUB.S $1,R4
    BNE listOne
listDone:
    WORD $0xe6bf4078
    WORD $0xe6bf5079
    MOVW R8->16,R6
    MOVW R9->16,R7
    MOVM.IA.W [R4-R7],(R0)
    SUB.S $1,R3
    BNE listRow
    RET
