//go:build arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// Like reedScatterARM, the cursors are raw addresses only within
// this NOSPLIT body. Walk masks and row addresses downwards.
// LDR R9,[R1,-R8,LSL #2] and STR R9,[R1,-R8,LSL #2].
#define FOUR_PUSH(w,hit,done) \
    CMP $0,w; BEQ done; \
hit: CLZ w,R8; WORD $0xe7119108; BIC.S R12>>R8,w; MOVB.W R3,-1(R9); \
    WORD $0xe7019108; BNE hit; \
done: SUB.S $1,R3
#define FOUR_COUNT(v) SUB v,R2,v; ADD $128,R2

TEXT ·fourFast512ScatterARM(SB),NOSPLIT,$0-8
    MOVW b+0(FP),R0
    ADD $1024,R0,R1
    ADD $1280,R0,R4
    MOVW $4,R2
init:
    ADD $128,R4,R5
    ADD $128,R5,R6
    ADD $128,R6,R7
    ADD $128,R7,R8
    ADD $128,R8,R9
    ADD $128,R9,R11
    ADD $128,R11,R12
    MOVM.IA.W [R4-R9,R11,R12],(R1)
    ADD $128,R12,R4
    SUB.S $1,R2
    BNE init
    SUB $4,R1
    MOVW limit+4(FP),R3
    ADD R3<<2,R0
    MOVW $0x80000000,R12
scan:
    MOVM.DB.W (R0),[R4-R7]
    FOUR_PUSH(R7,hit3,done3)
    FOUR_PUSH(R6,hit2,done2)
    FOUR_PUSH(R5,hit1,done1)
    FOUR_PUSH(R4,hit0,done0)
    BNE scan
    ADD $132,R1,R2
    SUB $124,R1
    MOVW $4,R3
lengths:
    MOVM.IA (R1),[R4-R9,R11,R12]
    FOUR_COUNT(R4); FOUR_COUNT(R5); FOUR_COUNT(R6); FOUR_COUNT(R7)
    FOUR_COUNT(R8); FOUR_COUNT(R9); FOUR_COUNT(R11); FOUR_COUNT(R12)
    MOVM.IA.W [R4-R9,R11,R12],(R1)
    SUB.S $1,R3
    BNE lengths
    RET

// R0 counts, R1 row end, R2 widths, R3 short IDs, R4 bins,
// R6..R7 positions, R8 bytes used, R9 terms. Each staged row
// is a complete run of words. No writes to a short destination.
TEXT ·fourFast512StageARM(SB),NOSPLIT,$4-32
    MOVW s+0(FP),R0
    ADD $1024,R0
    ADD $256,R0,R1
    ADD $4224,R0,R2
    ADD $256,R2,R3
    ADD $512,R3,R4
    MOVW first+16(FP),R6
    MOVW rows+20(FP),R7
    ADD R6,R2
    ADD R6<<1,R3
    ADD R6,R7
    MOVW used+12(FP),R8
    MOVW $0,R9
stage:
    MOVW.P 4(R0),R11
    MOVB.P R11,1(R2)
    ADD R11<<1,R11,R12
    ADD R12<<1,R4,R12
    MOVHU (R12),R14
    ADD R11,R9
    ADD $1,R14
    MOVH R14,(R12)
    CMP $3,R11
    BLO short
    ADD $3,R11,R12
    BIC $3,R12
    ADD R12,R8
    MOVW capacity+8(FP),R14
    CMP R14,R8
    BHI advance
    MOVW dst+4(FP),R5
    SUB R8,R14
    ADD R14,R5
    CMP $4,R11
    BHI several
    MOVW -4(R1),R14
    BIC.LO $255,R14
    ORR.LO R6,R14
    MOVW R14,(R5)
    B advance
several:
    SUB R12,R1
    SUB R11,R12,R11
    MOVW R11<<3,R11
    MOVW.P 4(R1),R14
    MOVW R14>>R11,R14
    MOVW R14<<R11,R14
    MOVW.P R14,4(R5)
    SUB $4,R12
rest:
    MOVW.P 4(R1),R14
    SUB.S $4,R12
    MOVW.P R14,4(R5)
    BNE rest
    B advance
short:
    CMP $1,R11
    BLO advance
    MOVBU.EQ -1(R1),R14
    MOVHU.HI -2(R1),R14
    MOVH R14,(R3)
advance:
    ADD $128,R1
    ADD $2,R3
    ADD $1,R6
    CMP R7,R6
    BNE stage
    MOVW R8,size+24(FP)
    MOVW R9,terms+28(FP)
    RET

// R0 reverse stream aliases dead masks. R1 widths, R2 short IDs,
// R3 buckets, R4 output, R5 end of staged words, R6..R7 positions.
// The input and output word ranges of this call are disjoint.
TEXT ·fourFast512PlaceARM(SB),NOSPLIT,$4-24
    MOVW s+0(FP),R0
    ADD $5248,R0,R1
    ADD $256,R1,R2
    ADD $512,R2,R3
    MOVW dst+4(FP),R4
    MOVW src+8(FP),R5
    MOVW size+12(FP),R6
    ADD R6,R5
    MOVW first+16(FP),R6
    MOVW end+20(FP),R7
    ADD R6,R1
    ADD R6<<1,R2
place:
    MOVBU.P 1(R1),R8
    ADD R8<<1,R8,R9
    ADD R9<<1,R3,R9
    CMP $3,R8
    BLO short
    MOVHU.HI 4(R9),R11
    SUB.HI $1,R11
    MOVH.HI R11,4(R9)
    ADD.HI R11,R0,R12
    MOVB.HI R6,(R12)
    MOVHU 2(R9),R11
    ADD $3,R8
    BIC $3,R8
    ADD R8,R11
    MOVH R11,2(R9)
    ADD R4,R11
words:
    MOVW.W -4(R5),R14
    SUB.S $4,R8
    MOVW.W R14,-4(R11)
    BNE words
    B advance
short:
    MOVHU 4(R9),R11
    MOVHU (R2),R14
    ADD R11,R0,R12
    CMP $1,R8
    MOVB.HS.W R14,-1(R12)
    MOVW.HI R14>>8,R14
    MOVB.HI.W R14,-1(R12)
    MOVB.W R6,-1(R12)
    SUB R0,R12
    MOVH R12,4(R9)
advance:
    ADD $2,R2
    ADD $1,R6
    CMP R7,R6
    BNE place
    RET
