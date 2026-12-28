//go:build arm.6 && armprobe && openingprobe && !purego

#include "textflag.h"

// Consume a binary octet, keep its high product byte in R4, and check
// the original bytes. LDRD reads four signed lanes, SADD16 accumulates.
#define READ \
    MOVM.IA.W (R1),[R4,R5]; ORR R4,R3; ORR R5,R3; ORR R5<<4,R4; MUL R12,R4,R4
#define LOOKUP(shift,stride) \
    AND R4>>shift,R11,R5; WORD $0xe18260d5; ADD $stride,R2; \
    WORD $0xe6188f16; WORD $0xe6199f17
#define HALF READ; LOOKUP(21,128); LOOKUP(25,128)
#define SAVE HALF; MOVW R4>>24,R5; MOVB.P R5,1(R14)
#define FULL READ; LOOKUP(21,2048)
#define FOUR(x) x; x; x; x
#define ROW(x,step,label) \
    MOVW $0,R8; MOVW $0,R9; FOUR(x); FOUR(x); FOUR(x); FOUR(x); \
    SUB $step,R2; WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); MOVW end-4(SP),R5; CMP R5,R0; BNE label; MOVW R3,ret+24(FP); RET

TEXT ·openARM(SB),NOSPLIT,$4-28
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW table+8(FP),R2
    MOVW keep+12(FP),R14
    MOVW m+16(FP),R4
    ADD R4<<4,R0,R4
    MOVW R4,end-4(SP)
    MOVW $0,R3
    MOVW $0x01020408,R12
    MOVW width+20(FP),R5
    MOVW $120,R11
    CMP $8,R5
    BEQ wideMask
    CMP $0,R14
    BNE saveRow
halfRow:
    ROW(HALF,4096,halfRow)
saveRow:
    ROW(SAVE,4096,saveRow)
wideMask:
    MOVW $2040,R11
wideRow:
    ROW(FULL,32768,wideRow)

// Each set bit belongs to one byte of the original word. CLZ/8 gives
// distance from the last byte. LDR R14,[R2,-R14,LSL #2] is always in
// bounds even on rejected input. Only BIC.S sets flags inside this loop.
#define SPARSE(reg,loop,next) \
    ORR reg,R3; CMP $0,reg; BEQ next; \
loop: CLZ reg,R14; BIC.S R12>>R14,reg; MOVW R14>>3,R14; WORD $0xe712e10e; \
    WORD $0xe688807e; WORD $0xe689947e; BNE loop; \
next: ADD $16,R2

TEXT ·openSparseARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW b+8(FP),R2
    ADD $12,R2
    MOVW m+12(FP),R4
    ADD R4<<4,R0,R4
    MOVW R4,end-4(SP)
    MOVW $0,R3
    MOVW $0x80000000,R12
sparseRow:
    MOVW $0,R8
    MOVW $0,R9
    MOVW $8,R11
sparseBlock:
    MOVM.IA.W (R1),[R4-R7]
    SPARSE(R4,hit0,done0)
    SPARSE(R5,hit1,done1)
    SPARSE(R6,hit2,done2)
    SPARSE(R7,hit3,done3)
    SUB.S $1,R11
    BNE sparseBlock
    SUB $512,R2
    WORD $0xe6bf4078
    WORD $0xe6bf5079
    MOVW R8->16,R6
    MOVW R9->16,R7
    MOVM.IA.W [R4-R7],(R0)
    MOVW end-4(SP),R5
    CMP R5,R0
    BNE sparseRow
    MOVW R3,ret+16(FP)
    RET
