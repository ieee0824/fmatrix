//go:build arm.6 && armprobe && braidprobe && !purego

#include "textflag.h"

// T[31-8*u-j] = B[4*j+u]. Each original 32-column block becomes
// exactly one word. CLZ therefore gives the direct (positive) index.
#define FOUR(a,b,c,d) \
    MOVM.IA.W (R5),[R6-R9]; MOVW R6,a(R2); MOVW R7,b(R2); MOVW R8,c(R2); MOVW R9,d(R2)

// Every byte contributes to R3 BEFORE a shift can destroy evidence
// of non-binary input. Even rejected words have CLZ in [0,31] on entry.
#define PACK \
    MOVM.IA.W (R1),[R4-R7]; ORR R4,R3; ORR R5,R3; ORR R5<<1,R4; \
    ORR R6,R3; ORR R6<<2,R4; ORR R7,R3; ORR R7<<3,R4; \
    MOVM.IA.W (R1),[R5-R7,R11]; ORR R5,R3; ORR R5<<4,R4; ORR R6,R3; ORR R6<<5,R4; \
    ORR R7,R3; ORR R7<<6,R4; ORR R11,R3; ORR.S R11<<7,R4

// LDR R6,[R2,R14,LSL #2]. Only BIC.S changes flags.
#define LOAD WORD $0xe792610e
#define CLEAR BIC.S R12>>R14,R4
#define ACC WORD $0xe6888076; WORD $0xe6899476
#define FOLD(hit,next) \
    PACK; BEQ next; hit: CLZ R4,R14; CLEAR; LOAD; ACC; BNE hit; next: ADD $128,R2
#define ISSUE(hit,next) \
    PACK; BEQ next; hit: CLZ R4,R14; LOAD; CLEAR; ACC; BNE hit; next: ADD $128,R2
#define CARRY(hit,next) \
    PACK; BEQ next; CLZ R4,R14; hit: LOAD; CLEAR; CLZ R4,R14; ACC; BNE hit; next: ADD $128,R2
#define ZERO MOVW $0,R8; MOVW $0,R9
#define END(label) \
    SUB $512,R2; WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
    MOVM.IA.W [R4-R7],(R0); MOVW end-4(SP),R5; CMP R5,R0; BNE label; MOVW R3,ret+24(FP); RET

TEXT ·braid32ARM(SB),NOSPLIT,$4-28
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW b+8(FP),R5
    MOVW tmp+12(FP),R2
    MOVW m+16(FP),R4
    ADD R4<<4,R0,R4
    MOVW R4,end-4(SP)
    MOVW $4,R12
transpose:
    FOUR(124,92,60,28)
    FOUR(120,88,56,24)
    FOUR(116,84,52,20)
    FOUR(112,80,48,16)
    FOUR(108,76,44,12)
    FOUR(104,72,40,8)
    FOUR(100,68,36,4)
    FOUR(96,64,32,0)
    ADD $128,R2
    SUB.S $1,R12
    BNE transpose
    SUB $512,R2
    MOVW $0,R3
    MOVW $0x80000000,R12
    MOVW mode+20(FP),R4
    CMP $1,R4
    BEQ issueRow
    BGT carryRow
foldRow:
    ZERO
    FOLD(f0,nf0)
    FOLD(f1,nf1)
    FOLD(f2,nf2)
    FOLD(f3,nf3)
    END(foldRow)
issueRow:
    ZERO
    ISSUE(i0,ni0)
    ISSUE(i1,ni1)
    ISSUE(i2,ni2)
    ISSUE(i3,ni3)
    END(issueRow)
carryRow:
    ZERO
    CARRY(c0,nc0)
    CARRY(c1,nc1)
    CARRY(c2,nc2)
    CARRY(c3,nc3)
    END(carryRow)
