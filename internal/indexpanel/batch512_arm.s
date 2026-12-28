//go:build arm.6 && armprobe && !purego && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// Paired masks refer only to the 255 original IDs. Place the appended
// selector's low byte at --end[row]. The ordinary forward scatter is
// independent, and old+2*high<=128 makes the two ranges disjoint.
// R0 mask base, R1 cursor[31], R2 pairs, R3 zero-based extra ID,
// R12 highest bit, R14 number of extra pairs. No unaligned word access.
TEXT ·batch512ExtrasARM(SB),NOSPLIT,$4-16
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
    MOVW pairs+4(FP),R2
    MOVW count+8(FP),R14
    MOVW $0,R3
    MOVW $0x80000000,R12
pair:
    MOVBU.P 1(R2),R4
    MOVBU.P 1(R2),R5
    WORD $0xe7906104 // LDR R6,[R0,R4,LSL #2]
    WORD $0xe7907105 // LDR R7,[R0,R5,LSL #2]
    AND.S R6,R7,R8
    BEQ next
    EOR R8,R6
    EOR R8,R7
    WORD $0xe7806104 // STR R6,[R0,R4,LSL #2]
    WORD $0xe7807105 // STR R7,[R0,R5,LSL #2]
scatter:
    CLZ R8,R9
    WORD $0xe711b109 // LDR R11,[R1,-R9,LSL #2]
    BIC.S R12>>R9,R8
    MOVB.W R3,-1(R11)
    WORD $0xe701b109 // STR R11,[R1,-R9,LSL #2]
    BNE scatter
next:
    ADD $1,R3
    CMP R14,R3
    BNE pair
    // Unbase all addresses before returning. Pack four counts into
    // one 32-bit word. high starts at offset 5248 of batch512Block.
    SUB $124,R1
    ADD $1280,R0,R2
    MOVW high+12(FP),R3
    MOVW $8,R12
lengths:
    MOVM.IA (R1),[R4-R7]
    SUB R4,R2,R4
    ADD $128,R2
    SUB R5,R2,R5
    ADD $128,R2
    SUB R6,R2,R6
    ADD $128,R2
    SUB R7,R2,R7
    ADD $128,R2
    MOVM.IA.W [R4-R7],(R1)
    ORR R5<<8,R4
    ORR R6<<16,R4
    ORR R7<<24,R4
    MOVW.P R4,4(R3)
    SUB.S $1,R12
    BNE lengths
    RET
