//go:build arm.6 && !purego && (!armprobe || signsprobe && tritprobe && code16probe && statesprobe)

#include "textflag.h"

// All operands below are register numbers, not 32-bit scalar values.
// Never touch R10. The nonzero frame preserves the caller's LR.
#define ADD16(d,n,m) WORD $(0xe6100f10+((n)<<16)+((d)<<12)+(m))
#define SUB16(d,n,m) WORD $(0xe6100f70+((n)<<16)+((d)<<12)+(m))
#define TWICE(x,y) ADD16(x,x,x); ADD16(y,y,y)
#define UNPACK3 \
    WORD $0xe68f3472; WORD $0xe68f5474; WORD $0xe68f7476; \
    WORD $0xe68f2072; WORD $0xe68f4074; WORD $0xe68f6076

// Natural 4-bit order. From rank n-1 to n the step is
// twice (B[k] - sum(B[:k])) for k=ctz(n). R1:R11 holds -sum(B[:k]).
#define DELTA(x,y) \
    ADD16(12,1,x); ADD16(14,11,y); SUB16(1,1,x); SUB16(11,11,y); \
    ADD16(x,12,12); ADD16(y,14,14)
#define ODD \
    ADD16(12,1,2); ADD16(14,11,3); MOVM.IA.W [R1,R11,R12,R14],(R0)
#define EVEN(x,y) ADD16(1,12,x); ADD16(11,14,y)
#define FOUR ODD; EVEN(4,5); ODD
#define EIGHT FOUR; EVEN(6,7); FOUR
#define SIXTEEN EIGHT; EVEN(8,9); EIGHT

// Six and seven inputs. R8:R9 is an even Gray rank, R11:R12 is
// the next odd one. Each odd update stores both slots. The frequent
// low three 2*B vectors stay live in R2:R3, R4:R5 and R6:R7.
#define LOW3 \
    MOVM.IA (R1),[R2,R4,R6]; UNPACK3; \
    ADD16(8,2,4); ADD16(9,3,5); ADD16(8,8,6); ADD16(9,9,7); \
    TWICE(2,3); TWICE(4,5); TWICE(6,7)
#define EXTRA(p) MOVW p(R1),R14; WORD $0xe688807e; WORD $0xe689947e
#define NEGATE MOVW $0,R14; SUB16(8,14,8); SUB16(9,14,9)
#define PLUS0 ADD16(11,8,2); ADD16(12,9,3); MOVM.IA.W [R8,R9,R11,R12],(R0)
#define MINUS0 SUB16(11,8,2); SUB16(12,9,3); MOVM.IA.W [R8,R9,R11,R12],(R0)
#define PLUS1 ADD16(8,11,4); ADD16(9,12,5)
#define MINUS1 SUB16(8,11,4); SUB16(9,12,5)
#define PLUS2 ADD16(8,11,6); ADD16(9,12,7)
#define MINUS2 SUB16(8,11,6); SUB16(9,12,7)
#define HIGHPLUS(p) \
    MOVW p(R1),R14; WORD $0xe68b807e; WORD $0xe68c947e; \
    WORD $0xe688807e; WORD $0xe689947e
#define HIGHMINUS(p) \
    MOVW p(R1),R14; WORD $0xe68f807e; WORD $0xe68f947e; \
    TWICE(8,9); SUB16(8,11,8); SUB16(9,12,9)
#define STRIP(x) PLUS0; PLUS1; MINUS0; x; PLUS0; MINUS1; MINUS0
#define G16 STRIP(PLUS2); HIGHPLUS(12); STRIP(MINUS2)
#define H16 STRIP(PLUS2); HIGHMINUS(12); STRIP(MINUS2)
#define G32 G16; HIGHPLUS(16); H16
#define H32 G16; HIGHMINUS(16); H16
#define G64 G32; HIGHPLUS(20); H32
#define G128 G64; HIGHPLUS(24); G32; HIGHMINUS(20); H32

// Common readers. Each table slot stores (0,2) and (1,3) as halfwords.
#define PLUS ADD16(8,8,6); ADD16(9,9,7)
#define STORE MOVM.IA.W [R8,R9],(R0)
#define EMIT \
    WORD $0xe6bf6078; WORD $0xe6bf7079; MOVW R8->16,R8; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R5)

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
    MOVW.P 20(R1),R3; AND R3<<3,R11,R4; AND R3>>5,R11,R5; \
    first; AND R3>>13,R11,R4; F5; AND R3>>21,R11,R5; PLUS; \
    F4; PLUS; B5; PLUS
#define NEXT4 B4; PLUS
#define MIX8 \
    MOVW 4(R1),R12; MOVW.P 20(R1),R3; \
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

TEXT ·tritSignsARM(SB),NOSPLIT,$16-24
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
    ADD R3,R1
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
    ADD R3,R1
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
    MOVHU.P 20(R1),R3
    MOVM.IA (R0),[R8,R9]
    PAIR; ENDPAIR
    STORE
    BNE sevenTwoAgain
    B sevenAdvance
sevenTwoLast:
    MOVHU.P 20(R1),R3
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
    MOVW.P 20(R1),R3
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
    MOVW.P 20(R1),R3
    MOVM.IA.W (R0),[R8,R9]
    PAIR; OTHER_PAIR; ENDPAIR
    EMIT
    BNE sevenFourLast
    RET
