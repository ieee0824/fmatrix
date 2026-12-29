//go:build arm.6 && !purego && (!armprobe || seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

#include "trit_signs_table.h"

// R0 advances through the four halfword sums at the back of dst.
// R1 points to the current 32-bit Gray words. R2 and R5 (R14 in
// the last pass) address two tables. R11,R12 hold 63*8 and 127*8.
// The Go g pointer R10 is never used. All table offsets are aligned.
#define SEVEN LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); NEGATE
#define SIX LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
#define CENTER(left,right) \
    SUB16(14,8,11); MOVW R14,left(SP); SUB16(14,9,12); MOVW R14,right(SP); \
    SUB $8,R0; MOVW R11,R8; MOVW R12,R9
#define FIX(left,right) \
    MOVW left(SP),R11; MOVW right(SP),R12; ADD16(8,8,11); ADD16(9,9,12)

// Positive LDRD from R2. R4 is the byte offset.
#define POS WORD $0xe18260d4
#define PLUS5 WORD $0xe18560d4
#define PLUS14 WORD $0xe18e60d4
#define NONE
#define RESET SUB $1536,R2
#define BITSA BIC R3<<3,R12,R4
#define BITSB AND R3>>4,R12,R4
#define BITSC BIC R3>>11,R11,R4
#define BITSD AND R3>>17,R11,R4
#define BITSE BIC R3>>23,R12,R4
#define START MOVW.P 4(R1),R3
#define CONT MOVW.P 4(R1),R3; MOVM.IA (R0),[R8,R9]
#define LAST MOVW.P 4(R1),R3; MOVM.IA.W (R0),[R8,R9]
#define ASC(read,first,add,back) \
    read; BITSA; first; BITSB; add; \
    POS; ADD $1024,R2; BITSC; PLUS; POS; ADD $512,R2; BITSD; PLUS; \
    POS; BITSE; PLUS; POS; back; PLUS
#define DESC(read,first,add,loadA) \
    read; BITSE; first; BITSD; add; \
    POS; SUB $512,R2; BITSC; PLUS; POS; SUB $1024,R2; BITSB; PLUS; \
    POS; BITSA; PLUS; loadA; PLUS

// Shared boundaries. A[127] = B[0], C[63] = D[0]. From those anchors
// read the first rank at a negative offset, the others positive.
// The high six bits of the word supply a positive E index in 64..127.
#define MINUS5 WORD $0xe10560d4
#define MINUS14 WORD $0xe10e60d4
#define DOWN WORD $0xe10260d4
#define SHARE(read,first,add,down,up,after) \
    read; AND R3<<3,R12,R4; first; BITSB; add; \
    POS; AND R3>>11,R11,R4; PLUS; down; BITSD; PLUS; up; BITSE; PLUS; up; after; PLUS
#define DEC SUB.S $1,R14
#define DEC2 SUB.S $2,R14
#define DEC4 SUB.S $4,R14
#define END CMP R0,R5

TEXT ·signSeamsARM(SB),NOSPLIT,$28-24
    MOVW b+8(FP),R1
    MOVW a+4(FP),R3
    MOVW R3,nextA-4(SP)
    MOVW $0,R3
stage:
    MOVW R3,pass-12(SP)
    MOVW w+12(FP),R0
    SEVEN; G128
    ADD $28,R1
    // LOW3..NEGATE leave the previous table's last entry in R11:R12.
    SEVEN
    MOVW mode+20(FP),R14
    CMP $3,R14
    BLO emitB
    CENTER(ac-16,bd-20)
emitB:
    G128
    ADD $28,R1
    SIX; G64
    ADD $24,R1
    SIX
    MOVW mode+20(FP),R14
    CMP $3,R14
    BLO emitD
    CENTER(ec-24,fd-28)
emitD:
    G64
    ADD $24,R1
    SIX
    MOVW mode+20(FP),R14
    CMP $3,R14
    BLO emitE
    FIX(ac-16,bd-20); FIX(ec-24,fd-28)
emitE:
    G64
    ADD $24,R1
    MOVW R1,nextB-8(SP)
    MOVW nextA-4(SP),R1
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R14
    ADD R14<<3,R5,R0
    MOVW w+12(FP),R2
    MOVW pass-12(SP),R3
    MOVW mode+20(FP),R6
    MOVW $504,R11
    MOVW $1016,R12
    AND $3,R14,R4
    CMP $3,R6
    BHS shared
    CMP $3,R3
    BEQ plainFinal
    MOVW R2,R5
    ADD $1024,R2
    CMP $0,R3
    BNE plainMiddle
    B plainFirst
plainFinal:
    MOVW R2,R14
    ADD $1024,R2
    B plainLast
shared:
    CMP $3,R3
    BEQ jointFinal
    ADD $2544,R2,R5
    ADD $1016,R2
    CMP $0,R3
    BNE jointMiddle
    B jointFirst
jointFinal:
    ADD $2544,R2,R14
    ADD $1016,R2
    B jointLast
resume:
    MOVW R1,nextA-4(SP)
    MOVW nextB-8(SP),R1
    MOVW pass-12(SP),R3
    ADD $1,R3
    B stage

plainFirst:
    CMP $0,R6
    BEQ plainFirstOne
    CMP $1,R6
    BNE plainFirstTurn
    TST $1,R4
    ADD.NE $1,R14
    BNE plainFirstPairLast
plainFirstPairLoop:
    ASC(START,WORD $0xe18580d4,NONE,RESET)
    STORE
plainFirstPairLast:
    ASC(START,WORD $0xe18580d4,NONE,RESET)
    STORE
    DEC2
    BNE plainFirstPairLoop
    B resume
plainFirstTurn:
    TST $1,R4
    ADD.NE $1,R14
    ADD.NE $1536,R2
    BNE plainFirstTurnLast
plainFirstTurnLoop:
    ASC(START,WORD $0xe18580d4,NONE,NONE)
    STORE
plainFirstTurnLast:
    DESC(START,WORD $0xe18280d4,NONE,PLUS5)
    STORE
    DEC2
    BNE plainFirstTurnLoop
    B resume
plainFirstOne:
    ASC(START,WORD $0xe18580d4,NONE,RESET)
    STORE
    DEC
    BNE plainFirstOne
    B resume

plainMiddle:
    CMP $0,R6
    BEQ plainMiddleOne
    CMP $1,R6
    BNE plainMiddleTurn
    TST $1,R4
    ADD.NE $1,R14
    BNE plainMiddlePairLast
plainMiddlePairLoop:
    ASC(CONT,PLUS5,PLUS,RESET)
    STORE
plainMiddlePairLast:
    ASC(CONT,PLUS5,PLUS,RESET)
    STORE
    DEC2
    BNE plainMiddlePairLoop
    B resume
plainMiddleTurn:
    TST $1,R4
    ADD.NE $1,R14
    ADD.NE $1536,R2
    BNE plainMiddleTurnLast
plainMiddleTurnLoop:
    ASC(CONT,PLUS5,PLUS,NONE)
    STORE
plainMiddleTurnLast:
    DESC(CONT,POS,PLUS,PLUS5)
    STORE
    DEC2
    BNE plainMiddleTurnLoop
    B resume
plainMiddleOne:
    ASC(CONT,PLUS5,PLUS,RESET)
    STORE
    DEC
    BNE plainMiddleOne
    B resume

plainLast:
    CMP $0,R6
    BEQ plainLastOne
    CMP $1,R6
    BNE plainLastTurn
    TST $1,R4
    BNE plainLastPairLast
plainLastPairLoop:
    ASC(LAST,PLUS14,PLUS,RESET)
    EMIT
plainLastPairLast:
    ASC(LAST,PLUS14,PLUS,RESET)
    EMIT
    END
    BNE plainLastPairLoop
    RET
plainLastTurn:
    TST $1,R4
    ADD.NE $1536,R2
    BNE plainLastTurnLast
plainLastTurnLoop:
    ASC(LAST,PLUS14,PLUS,NONE)
    EMIT
plainLastTurnLast:
    DESC(LAST,POS,PLUS,PLUS14)
    EMIT
    END
    BNE plainLastTurnLoop
    RET
plainLastOne:
    ASC(LAST,PLUS14,PLUS,RESET)
    EMIT
    END
    BNE plainLastOne
    RET

jointFirst:
    CMP $3,R6
    BEQ jointFirstOne
    CMP $4,R6
    BNE jointFirstFour
    TST $1,R4
    ADD.NE $1,R14
    BNE jointFirstPairLast
jointFirstPairLoop:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,NONE)
    STORE
jointFirstPairLast:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,DEC2)
    STORE
    BNE jointFirstPairLoop
    B resume
jointFirstFour:
    ADD $3,R14
    BIC $3,R14
    CMP $1,R4
    BEQ jointFirstFour1
    CMP $2,R4
    BEQ jointFirstFour2
    CMP $3,R4
    BEQ jointFirstFour3
jointFirstFourLoop:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,NONE)
    STORE
jointFirstFour3:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,NONE)
    STORE
jointFirstFour2:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,NONE)
    STORE
jointFirstFour1:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,DEC4)
    STORE
    BNE jointFirstFourLoop
    B resume
jointFirstOne:
    SHARE(START,WORD $0xe10280d4,NONE,MINUS5,PLUS5,DEC)
    STORE
    BNE jointFirstOne
    B resume

jointMiddle:
    CMP $3,R6
    BEQ jointMiddleOne
    CMP $4,R6
    BNE jointMiddleFour
    TST $1,R4
    ADD.NE $1,R14
    BNE jointMiddlePairLast
jointMiddlePairLoop:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,NONE)
    STORE
jointMiddlePairLast:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,DEC2)
    STORE
    BNE jointMiddlePairLoop
    B resume
jointMiddleFour:
    ADD $3,R14
    BIC $3,R14
    CMP $1,R4
    BEQ jointMiddleFour1
    CMP $2,R4
    BEQ jointMiddleFour2
    CMP $3,R4
    BEQ jointMiddleFour3
jointMiddleFourLoop:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,NONE)
    STORE
jointMiddleFour3:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,NONE)
    STORE
jointMiddleFour2:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,NONE)
    STORE
jointMiddleFour1:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,DEC4)
    STORE
    BNE jointMiddleFourLoop
    B resume
jointMiddleOne:
    SHARE(CONT,DOWN,PLUS,MINUS5,PLUS5,DEC)
    STORE
    BNE jointMiddleOne
    B resume

jointLast:
    CMP $3,R6
    BEQ jointLastOne
    CMP $4,R6
    BNE jointLastFour
    TST $1,R4
    BNE jointLastPairLast
jointLastPairLoop:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
jointLastPairLast:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
    END
    BNE jointLastPairLoop
    RET
jointLastFour:
    CMP $1,R4
    BEQ jointLastFour1
    CMP $2,R4
    BEQ jointLastFour2
    CMP $3,R4
    BEQ jointLastFour3
jointLastFourLoop:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
jointLastFour3:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
jointLastFour2:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
jointLastFour1:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
    END
    BNE jointLastFourLoop
    RET
jointLastOne:
    SHARE(LAST,DOWN,PLUS,MINUS14,PLUS14,NONE)
    EMIT
    END
    BNE jointLastOne
    RET
