#include "trit_signs_table.h"

// One raw sign bit per column, one independent nibble per lookup.
// R2 walks the physical tables; advancing after each load hides part of
// the load-to-add dependency. Restore R2 after the final group.
#define NREAD WORD $0xe18260d4; ADD $128,R2; PLUS
#define NINIT WORD $0xe18280d4; ADD $128,R2
#define FIRST8(first) \
    AND R3<<3,R11,R4; first; AND R3>>1,R11,R4; NREAD; \
    AND R3>>5,R11,R4; NREAD; AND R3>>9,R11,R4; NREAD; \
    AND R3>>13,R11,R4; NREAD; AND R3>>17,R11,R4; NREAD; \
    AND R3>>21,R11,R4; NREAD; AND R3>>25,R11,R4; NREAD
#define LAST8(back) \
    AND R3<<3,R11,R4; NREAD; AND R3>>1,R11,R4; NREAD; \
    AND R3>>5,R11,R4; NREAD; AND R3>>9,R11,R4; NREAD; \
    AND R3>>13,R11,R4; NREAD; AND R3>>17,R11,R4; NREAD; \
    AND R3>>21,R11,R4; NREAD; AND R3>>25,R11,R4; \
    WORD $0xe18260d4; SUB $back,R2; PLUS

// Six-column cyclic displacements. First lookup moves backward,
// the next g/2 forward, and the rest backward. Keep R2 across rows.
#define B4 WORD $0xe12260d4
#define F4 WORD $0xe1a260d4
#define B5 WORD $0xe12260d5
#define F5 WORD $0xe1a260d5
#define INIT4 WORD $0xe12280d4
#define MIX4(first) \
    MOVW.P STEP4(R1),R3; AND R3<<3,R11,R4; AND R3>>5,R11,R5; \
    first; AND R3>>13,R11,R4; F5; AND R3>>21,R11,R5; PLUS; \
    F4; PLUS; B5; PLUS
#define NEXT4 B4; PLUS
#define MIX8 \
    MOVW 4(R1),R12; MOVW.P STEP8(R1),R3; \
    AND R3<<3,R11,R4; AND R3>>5,R11,R5; INIT4; AND R3>>13,R11,R4; \
    F5; AND R3>>21,R11,R5; PLUS; F4; AND R12<<3,R11,R4; PLUS; \
    F5; AND R12>>5,R11,R5; PLUS; F4; AND R12>>13,R11,R4; PLUS; \
    B5; AND R12>>21,R11,R5; PLUS; B4; PLUS; B5; PLUS

// Each pair of seven-column groups gets its own cyclic cursor.
// Four groups fit at 4 KiB, but crossing two 128-entry groups in one
// signed displacement would exceed one byte. R2 and R12 never mix.
#define SECOND_BACK WORD $0xe12c60d4
#define SECOND_FORWARD WORD $0xe1ac60d4
#define PAIR \
    AND R3<<3,R11,R4; B4; AND R3>>5,R11,R4; PLUS; F4
#define OTHER_PAIR \
    AND R3>>13,R11,R4; PLUS; SECOND_BACK; AND R3>>21,R11,R4; PLUS; SECOND_FORWARD
#define ENDPAIR SUB.S $1,R14; PLUS

TEXT ENTRY(SB),NOSPLIT,$16-24
    MOVW b+8(FP),R1
    MOVW $0,R3
    MOVW mode+20(FP),R12
    CMP $2,R12
    BHS sixStage

fourStage:
    MOVW R3,start-8(SP)
    MOVW $16,R4
    CMP $1,R12
    MOVW.EQ $32,R4
    ADD R4<<4,R1,R4
    MOVW R4,stop-16(SP)
    MOVW w+12(FP),R0
fourGroup:
    MOVM.IA.W (R1),[R2,R4,R6,R8]
    MOVW R1,nextB-4(SP)
    UNPACK3
    WORD $0xe68f9478
    WORD $0xe68f8078
    MOVW $0,R1
    MOVW $0,R11
    DELTA(2,3)
    DELTA(4,5)
    DELTA(6,7)
    DELTA(8,9)
    SIXTEEN
    MOVW nextB-4(SP),R1
    MOVW stop-16(SP),R14
    CMP R14,R1
    BNE fourGroup
    MOVW dst+0(FP),R5
    MOVW a+4(FP),R1
    MOVW w+12(FP),R2
    MOVW m+16(FP),R14
    MOVW $120,R11
    MOVW start-8(SP),R3
    CMP $0,R3
    BNE fourLast
    MOVW mode+20(FP),R12
    CMP $1,R12
    BEQ fourSingle
    ADD R14<<3,R5,R0
fourFirstRow:
    MOVW.P 4(R1),R3
    FIRST8(NINIT)
    MOVW.P 12(R1),R3
    LAST8(1920)
    STORE
    SUB.S $1,R14
    BNE fourFirstRow
    MOVW $8,R3
    MOVW nextB-4(SP),R1
    MOVW $0,R12
    B fourStage
fourLast:
    ADD $8,R1
    ADD R14<<3,R5,R0
fourLastRow:
    MOVM.IA.W (R0),[R8,R9]
    MOVW.P 4(R1),R3
    FIRST8(NREAD)
    MOVW.P 12(R1),R3
    LAST8(1920)
    EMIT
    SUB.S $1,R14
    BNE fourLastRow
    RET
fourSingle:
fourSingleRow:
    MOVW.P 4(R1),R3
    FIRST8(NINIT)
    MOVW.P 4(R1),R3
    FIRST8(NREAD)
    MOVW.P 4(R1),R3
    FIRST8(NREAD)
    MOVW.P 4(R1),R3
    LAST8(3968)
    EMIT
    SUB.S $1,R14
    BNE fourSingleRow
    RET

sixStage:
    MOVW R3,start-8(SP)
    MOVW $4,R4
    CMP $0,R3
    CMP.EQ $3,R12
    MOVW.EQ $8,R4
    MOVW R4,count-12(SP)
    ADD R4<<1,R4,R4
    ADD R4<<3,R1,R4
    MOVW R4,stop-16(SP)
    MOVW w+12(FP),R0
sixGroup:
    LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
    G64
    ADD $24,R1
    MOVW stop-16(SP),R14
    CMP R14,R1
    BNE sixGroup
    MOVW R1,nextB-4(SP)
    MOVW dst+0(FP),R0
    MOVW a+4(FP),R1
    MOVW w+12(FP),R2
    MOVW start-8(SP),R3
    MOVW count-12(SP),R4
    MOVW m+16(FP),R14
    OFFSET
    ADD $512,R2
    ADD R14<<3,R0
    MOVW $2048,R11
    SUB $8,R11
    CMP $0,R3
    BNE sixAgain
    CMP $8,R4
    BEQ sixFirstEight
sixFirstFour:
    MIX4(INIT4)
    STORE
    SUB.S $1,R14
    BNE sixFirstFour
    B sixAdvance
sixFirstEight:
    MIX8
    STORE
    SUB.S $1,R14
    BNE sixFirstEight
    B sixAdvance
sixAgain:
sixAgainRow:
    MOVM.IA (R0),[R8,R9]
    MIX4(NEXT4)
    STORE
    SUB.S $1,R14
    BNE sixAgainRow
sixAdvance:
    MOVW nextB-4(SP),R1
    MOVW start-8(SP),R3
    MOVW count-12(SP),R4
    MOVW mode+20(FP),R12
    ADD R4,R3
    CMP $12,R3
    BLO sixStage

sevenStage:
    MOVW R3,start-8(SP)
    MOVW $2,R4
    CMP $3,R12
    MOVW.EQ $4,R4
    MOVW R4,count-12(SP)
    RSB R4<<3,R4,R4
    ADD R4<<2,R1,R4
    MOVW R4,stop-16(SP)
    MOVW w+12(FP),R0
sevenGroup:
    LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); NEGATE
    G128
    ADD $28,R1
    MOVW stop-16(SP),R14
    CMP R14,R1
    BNE sevenGroup
    MOVW R1,nextB-4(SP)
    MOVW dst+0(FP),R5
    MOVW a+4(FP),R1
    MOVW w+12(FP),R2
    MOVW start-8(SP),R3
    MOVW count-12(SP),R4
    MOVW m+16(FP),R14
    OFFSET
    ADD $1024,R2
    ADD R14<<3,R5,R0
    MOVW $2048,R11
    SUB $8,R11
    ADD R4,R3
    CMP $2,R4
    BNE sevenFour
    CMP $20,R3
    BEQ sevenTwoLast
sevenTwoAgain:
    MOVHU.P STEP2(R1),R3
    MOVM.IA (R0),[R8,R9]
    PAIR; ENDPAIR
    STORE
    BNE sevenTwoAgain
    B sevenAdvance
sevenTwoLast:
    MOVHU.P STEP2(R1),R3
    MOVM.IA.W (R0),[R8,R9]
    PAIR; ENDPAIR
    EMIT
    BNE sevenTwoLast
    RET
sevenFour:
    ADD $2048,R2,R12
    CMP $20,R3
    BEQ sevenFourLast
sevenFourAgain:
    MOVW.P STEP4(R1),R3
    MOVM.IA (R0),[R8,R9]
    PAIR; OTHER_PAIR; ENDPAIR
    STORE
    BNE sevenFourAgain
sevenAdvance:
    MOVW nextB-4(SP),R1
    MOVW start-8(SP),R3
    MOVW count-12(SP),R4
    MOVW mode+20(FP),R12
    ADD R4,R3
    B sevenStage
sevenFourLast:
    MOVW.P STEP4(R1),R3
    MOVM.IA.W (R0),[R8,R9]
    PAIR; OTHER_PAIR; ENDPAIR
    EMIT
    BNE sevenFourLast
    RET
