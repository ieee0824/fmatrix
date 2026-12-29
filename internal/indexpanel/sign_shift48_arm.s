//go:build arm.6 && !purego && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "trit_signs_table.h"

// Each shifted pair contributes its translation with the opposite
// sign to the correction carried forward to E of the last sweep.
#define B6 LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
#define B7 LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); NEGATE
#define CENTER \
    SUB16(14,8,11); MOVW dx-4(SP),R8; ADD16(14,8,14); MOVW R14,dx-4(SP); MOVW R11,R8; \
    SUB16(14,9,12); MOVW dy-8(SP),R9; ADD16(14,9,14); MOVW R14,dy-8(SP); MOVW R12,R9; \
    SUB $8,R0
#define PAIR6 \
    B6; G64; ADD $24,R1; B6; CENTER; G64; ADD $24,R1
#define PAIR7 \
    B7; G128; ADD $28,R1; B7; CENTER; G128; ADD $28,R1
#define FIX \
    MOVW dx-4(SP),R11; MOVW dy-8(SP),R12; ADD16(8,8,11); ADD16(9,9,12)
#define EMPTY
#define OPEN WORD $0xe10280d4
#define LDA WORD $0xe10260d4
#define LDB WORD $0xe18260d4
#define LDC WORD $0xe10560d4
#define LDD WORD $0xe18560d4
#define LDE WORD $0xe10c60d4
#define LDF WORD $0xe18c60d4
#define LDG WORD $0xe10e60d4
#define LDH WORD $0xe18e60d4
#define CONT MOVM.IA (R0),[R8,R9]
#define HI0 MOVHU -4(R1),R4
#define HI1 MOVHU -6(R1),R4
#define COUNTER MOVW end-20(SP),R3
#define WIDE(first,init,plus,load,finish) \
    MOVW.P 12(R1),R3; init; AND R3,R11,R4; first; AND R3>>6,R11,R4; plus; \
    LDB; AND R3>>12,R11,R4; PLUS; LDC; AND R3>>18,R11,R4; PLUS; \
    LDD; AND R3@>24,R11,R4; PLUS; LDE; load; AND $6,R3; PLUS; \
    ORR R4<<3,R3; AND R3<<2,R11,R4; LDF; AND R3>>4,R11,R4; PLUS; \
    LDG; AND R3>>10,R11,R4; PLUS; LDH; finish; PLUS; STORE
#define FINAL \
    MOVW.P 4(R1),R3; MOVM.IA.W (R0),[R8,R9]; AND R3<<3,R12,R4; LDA; \
    AND R3>>4,R12,R4; PLUS; LDB; AND R3>>11,R11,R4; PLUS; LDG; \
    AND R3>>17,R11,R4; PLUS; LDH; BIC R3>>23,R12,R4; PLUS; LDH; PLUS; EMIT

TEXT ·signShift48ARM(SB),NOSPLIT,$20-20
    MOVW b+8(FP),R1
    MOVW $0,R3
    MOVW R3,dx-4(SP)
    MOVW R3,dy-8(SP)
wide:
    MOVW R3,phase-12(SP)
    MOVW w+12(FP),R0
    PAIR6
    PAIR6
    PAIR6
    PAIR6
    MOVW R1,next-16(SP)
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R3
    ADD R3<<3,R5,R0
    ADD R3<<4,R5,R5
    MOVW R5,end-20(SP)
    AND $3,R3,R4
    MOVW w+12(FP),R2
    ADD $504,R2
    ADD $1016,R2,R5
    ADD $1016,R5,R12
    ADD $1016,R12,R14
    MOVW $504,R11
    MOVW phase-12(SP),R3
    MOVW a+4(FP),R1
    ADD R3<<2,R1
    CMP $0,R3
    BNE middle
opening:
    CMP $1,R4
    BEQ opening1
    CMP $2,R4
    BEQ opening2
    CMP $3,R4
    BEQ opening3
opening4:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening3:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening2:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening1:
    WIDE(OPEN,EMPTY,EMPTY,HI0,COUNTER)
    CMP R3,R0
    BNE opening4
    MOVW next-16(SP),R1
    MOVW $1,R3
    B wide
middle:
    CMP $1,R4
    BEQ middle1
    CMP $2,R4
    BEQ middle2
    CMP $3,R4
    BEQ middle3
middle4:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle3:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle2:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle1:
    WIDE(LDA,CONT,PLUS,HI1,COUNTER)
    CMP R3,R0
    BNE middle4
    MOVW next-16(SP),R1
    MOVW w+12(FP),R0
    PAIR7
    PAIR6
    B6; FIX; G64; ADD $24,R1
    MOVW a+4(FP),R1
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R3
    ADD R3<<3,R5,R0
    ADD R3<<3,R1
    ADD R3<<2,R1
    AND $3,R3,R4
    MOVW w+12(FP),R2
    ADD $2544,R2,R14
    ADD $1016,R2
    MOVW $504,R11
    MOVW $1016,R12
last:
    CMP $1,R4
    BEQ last1
    CMP $2,R4
    BEQ last2
    CMP $3,R4
    BEQ last3
last4:
    FINAL
last3:
    FINAL
last2:
    FINAL
last1:
    FINAL
    CMP R0,R5
    BNE last4
    RET
