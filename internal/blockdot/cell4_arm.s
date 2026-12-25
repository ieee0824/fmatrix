//go:build arm.6 && !purego

#include "textflag.h"

// Same four instructions to load the arguments in every case. R14
// counts cells so the code stream can be indexed independently of B.
// All routines have the same stack frame; LR is restored on return.
#define BEGIN \
    MOVW src+0(FP),R0; \
    MOVW order+12(FP),R1; \
    MOVW dst+4(FP),R2; \
    MOVW n+8(FP),R3; \
    MOVW $0,R14
// Pair two 4-byte rows (R4,R5), sign-extend and emit four columns.
#define EMIT4 \
    WORD $0xe6846815; \
    WORD $0xe6857854; \
    WORD $0xe68f8076; \
    WORD $0xe68f9476; \
    WORD $0xe68fb077; \
    WORD $0xe68fc477; \
    MOVM.IA.W [R8,R9,R11,R12], (R2)
#define REPEAT \
    ADD $16,R0; \
    SUB.S $1,R3; \
    BNE again; \
    RET

TEXT ·cellAC(SB),NOSPLIT,$4-16
    BEGIN
again:
    MOVW (R0),R4
    MOVW 8(R0),R5
    EMIT4
    MOVW 4(R0),R4
    MOVW 12(R0),R5
    EMIT4
    REPEAT

TEXT ·cellAB(SB),NOSPLIT,$4-16
    BEGIN
again:
    MOVW (R0),R4
    MOVW 4(R0),R5
    EMIT4
    MOVW 8(R0),R4
    MOVW 12(R0),R5
    EMIT4
    REPEAT

TEXT ·cellAD(SB),NOSPLIT,$4-16
    BEGIN
again:
    MOVW (R0),R4
    MOVW 12(R0),R5
    EMIT4
    MOVW 4(R0),R4
    MOVW 8(R0),R5
    EMIT4
    REPEAT

// Reuse the flags of CMP across both expansions. PKH, SXTB16 and
// the multiple stores leave them intact. Exactly four B rows load.
#define CHOOSE \
    CMP $1,R6; \
    MOVW (R0),R4; \
    MOVW.LT 8(R0),R5; \
    MOVW.EQ 4(R0),R5; \
    MOVW.GT 12(R0),R5; \
    EMIT4; \
    MOVW.EQ 8(R0),R4; \
    MOVW.NE 4(R0),R4; \
    MOVW.GT 8(R0),R5; \
    MOVW.LE 12(R0),R5; \
    EMIT4

TEXT ·cell16(SB),NOSPLIT,$4-16
    BEGIN
again:
    WORD $0xe7d1612e // LDRB R6, [R1, R14, LSR #2]
    ADD $1,R14
    CHOOSE
    REPEAT

TEXT ·cell4(SB),NOSPLIT,$4-16
    BEGIN
again:
    MOVBU.P 1(R1),R6
    CHOOSE
    REPEAT

// A single skewed natural-order cell: load signed bytes, combine
// the two halves with PKHBT and write the eight table entries once.
// No read before or after the sixteen-byte input is needed.
TEXT ·tableSingle4(SB),NOSPLIT|NOFRAME,$0-8
    MOVW src+0(FP),R0
    MOVW dst+4(FP),R2
    MOVB 0(R0),R4
    MOVB 8(R0),R5
    WORD $0xe6848815
    MOVB 1(R0),R4
    MOVB 9(R0),R5
    WORD $0xe6849815
    MOVB 2(R0),R4
    MOVB 10(R0),R5
    WORD $0xe684b815
    MOVB 3(R0),R4
    MOVB 11(R0),R5
    WORD $0xe684c815
    MOVM.IA.W [R8,R9,R11,R12],(R2)
    MOVB 4(R0),R4
    MOVB 12(R0),R5
    WORD $0xe6848815
    MOVB 5(R0),R4
    MOVB 13(R0),R5
    WORD $0xe6849815
    MOVB 6(R0),R4
    MOVB 14(R0),R5
    WORD $0xe684b815
    MOVB 7(R0),R4
    MOVB 15(R0),R5
    WORD $0xe684c815
    MOVM.IA.W [R8,R9,R11,R12],(R2)
    RET
