//go:build arm.6 && armprobe && circuitprobe && overlapprobe && !purego

#include "textflag.h"

// R11 consumes full words from below, R1 tails and counts from above.
// A halfword SADD16 updates GE, leaving the SUBS branch flags intact.
#define BEGIN \
    MOVW dst+0(FP),R0; MOVW data+4(FP),R11; MOVW w+8(FP),R2; \
    MOVW n+12(FP),R1; ADD R11,R1; MOVW $4088,R3
#define FINISH(label) \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); CMP R11,R1; BNE label; RET
#define READ WORD $0xe18260d5
#define PLUS WORD $0xe6188f16; WORD $0xe6199f17
#define JOIN ORR R4<<12,R5; AND R5>>8,R3,R5
#define STEPS \
    READ; AND R4>>4,R3,R5; PLUS; READ; AND R4>>12,R3,R5; PLUS; \
    READ; AND R4>>20,R3,R5; PLUS; READ
#define EARLY SUB.S $1,R12; PLUS
#define LATE PLUS; SUB.S $1,R12
#define EARLYT SUB.S $32,R12; PLUS
#define LATET PLUS; SUB.S $32,R12
#define HEAD(row,tail,test,out,schedule) \
row: MOVBU.W -1(R1),R5; MOVW $0,R8; MOVW $0,R9; SUB.S $32,R5,R12; BLT test; \
tail: MOVBU.W -1(R1),R4; JOIN; READ; schedule; BGE tail; \
test: ADD.S $32,R12; BEQ out
#define OPEN MOVW.P 4(R11),R4; JOIN; STEPS; EARLY
#define TWO(out) OPEN; BEQ out; OPEN; BEQ out

TEXT ·circuitLastARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(last,lt,lb,le,LATET)
lw:
    OPEN
    BNE lw
le:
    FINISH(last)

TEXT ·circuitTailARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(tail,tt,tb,te,EARLYT)
tw:
    MOVW.P 4(R11),R4
    JOIN
    STEPS
    LATE
    BNE tw
te:
    FINISH(tail)

TEXT ·circuitBothARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(both,bt,bb,be,EARLYT)
bw:
    OPEN
    BNE bw
be:
    FINISH(both)

// Load the next word only after decrementing the group count. There is
// no read at the end of the stream, including when it ends on a page.
TEXT ·circuitLeadARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(lead,at,ab,ae,EARLYT)
    MOVW.P 4(R11),R4
aw:
    JOIN
    STEPS
    SUB.S $1,R12
    MOVW.NE.P 4(R11),R4
    PLUS
    BNE aw
ae:
    FINISH(lead)

// First two words retain the carry from the preceding byte. Every
// later word is a closed walk. Recover its incoming sign from bit 31.
TEXT ·circuitChainARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(chain,ct,cb,ce,EARLYT)
    TWO(ce)
cw:
    MOVW.P 4(R11),R4
    MOVW R4@>28,R5
    AND R3,R5
    STEPS
    EARLY
    BNE cw
ce:
    FINISH(chain)

TEXT ·circuitRingARM(SB),NOSPLIT,$0-16
    BEGIN
    HEAD(ring,rt,rb,re,EARLYT)
    TWO(re)
rw:
    MOVW.P 4(R11),R4
    AND R4@>28,R3,R5
    STEPS
    EARLY
    BNE rw
re:
    FINISH(ring)

// Address pairs in R4/R5 and two disjoint LDRD results. R14 is saved
// by the Go prologue. Never touch the goroutine register R10.
TEXT ·circuitPipeARM(SB),NOSPLIT,$4-16
    BEGIN
    HEAD(pipe,pt,pb,pe,EARLYT)
    TWO(pe)
    MOVW.P 4(R11),R14
pw:
    AND R14@>28,R3,R4
    AND R14>>4,R3,R5
    WORD $0xe18260d4 // LDRD R6,R7,[R2,R4]
    AND R14>>12,R3,R4
    PLUS
    READ
    AND R14>>20,R3,R14
    SUB.S $1,R12
    PLUS
    WORD $0xe18260d4 // LDRD R6,R7,[R2,R4]
    WORD $0xe18240de // LDRD R4,R5,[R2,R14]
    MOVW.NE.P 4(R11),R14
    PLUS
    WORD $0xe6188f14 // SADD16 R8,R8,R4
    WORD $0xe6199f15 // SADD16 R9,R9,R5
    BNE pw
pe:
    FINISH(pipe)
