//go:build arm.6 && armprobe && overlapprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"

// Each half interleaves two signs. Entries are [B,-P] and [P,-B].
TEXT ·overlapTableARM(SB),NOSPLIT,$0-8
    MOVW w+0(FP),R0
    MOVW b+4(FP),R2
    ADD $2048,R0,R1
    MOVW $0,R8
    MOVW $0,R9
    MOVW $0,R12
    MOVW $128,R3
table:
    MOVW.P 4(R2),R5
    SHELFHALF
    MOVM.IA.W [R5,R7],(R0)
    WORD $0xe6188f15
    WORD $0xe6199f17
    MOVM.IA.W [R8,R9],(R1)
    WORD $0xe61c4f78
    WORD $0xe61c6f79
    MOVM.IA.W [R4,R6],(R0)
    WORD $0xe61c4f75
    WORD $0xe61c6f77
    MOVM.IA.W [R4,R6],(R1)
    SUB.S $1,R3
    BNE table
    RET

// R11 advances in words. R1 retreats in bytes. Every row has a
// header, including empty rows. The pointers meet exactly once.
#define START(mask) \
    MOVW dst+0(FP),R0; MOVW data+4(FP),R11; MOVW w+8(FP),R2; \
    MOVW n+12(FP),R1; ADD R11,R1; MOVW $mask,R3
#define ZERO MOVW $0,R8; MOVW $0,R9
#define FINISH(label) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); CMP R11,R1; BNE label; RET
#define READ WORD $0xe18260d5
#define PLUS WORD $0xe6188f16; WORD $0xe6199f17
#define MINUS WORD $0xe6188f76; WORD $0xe6199f77
#define JOIN ORR R4<<12,R5; AND R5>>8,R3,R5
#define DX1 AND R4>>4,R3,R5
#define DX2 AND R4>>12,R3,R5
#define DX3 AND R4>>20,R3,R5
#define PLAIN READ; PLUS; DX1; READ; PLUS; DX2; READ; PLUS; DX3; READ; PLUS
#define HIDE READ; DX1; PLUS; READ; DX2; PLUS; READ; DX3; PLUS; READ; PLUS
#define NINE(tail,test,words,out,steps) \
    BLT test; \
tail: MOVBU.W -1(R1),R4; JOIN; READ; PLUS; SUB.S $32,R12; BGE tail; \
test: ADD.S $32,R12; BEQ out; \
words: MOVW.P 4(R11),R4; JOIN; steps; SUB.S $1,R12; BNE words

TEXT ·overlapNineARM(SB),NOSPLIT,$0-16
    START(4088)
nine:
    MOVBU.W -1(R1),R5
    ZERO
    SUB.S $32,R5,R12
    NINE(nt,nb,nw,ne,PLAIN)
ne:
    FINISH(nine)

TEXT ·overlapStaggerARM(SB),NOSPLIT,$0-16
    START(4088)
stagger:
    MOVBU.W -1(R1),R5
    ZERO
    SUB.S $32,R5,R12
    NINE(st,sb,sw,se,HIDE)
se:
    FINISH(stagger)

TEXT ·overlapEndpointARM(SB),NOSPLIT,$4-16
    START(4088)
    ADD $4080,R2,R14
endpoint:
    MOVBU.W -1(R1),R5
    AND $127,R5,R12
    TST $128,R5
    MOVW.EQ $0,R8
    MOVW.EQ $0,R9
    MOVM.IA.NE (R14),[R8,R9]
    MOVW R5<<4,R5
    SUB.S $32,R12
    NINE(et,eb,ew,ee,HIDE)
ee:
    FINISH(endpoint)

// One mask serves all four shifted byte positions. For the last
// three entries, compute the next offset while waiting for LDRD.
#define SEPARATE(tail,test,words,out,op) \
    SUB.S $32,R12; BLT test; \
tail: MOVBU.W -1(R1),R5; MOVW R5<<3,R5; READ; op; SUB.S $32,R12; BGE tail; \
test: ADD.S $32,R12; BEQ out; \
words: MOVW.P 4(R11),R4; AND R4<<3,R3,R5; \
    READ; AND R4>>5,R3,R5; op; READ; AND R4>>13,R3,R5; op; \
    READ; AND R4>>21,R3,R5; op; READ; op; SUB.S $1,R12; BNE words

TEXT ·overlapSeparateARM(SB),NOSPLIT,$0-16
    START(2040)
direct:
    MOVBU.W -1(R1),R12
    ZERO
    SEPARATE(pt,pb,pw,negative,PLUS)
negative:
    MOVBU.W -1(R1),R12
    SEPARATE(mt,mb,mw,emit,MINUS)
emit:
    FINISH(direct)

TEXT ·overlapBookARM(SB),NOSPLIT,$4-20
    START(2040)
codes:
    MOVBU.W -1(R1),R4
    MOVW book+16(FP),R14
    ADD R4<<1,R14
    MOVBU (R14),R12
    ZERO
    SEPARATE(ct,cb,cw,takeMinus,PLUS)
takeMinus:
    MOVBU 1(R14),R12
    SEPARATE(dt,db,dw,write,MINUS)
write:
    FINISH(codes)
