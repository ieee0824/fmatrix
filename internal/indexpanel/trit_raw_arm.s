//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// ABI0 leaf. R0 destination, R1 B, R2 ascending bytes, R3 row count.
// R4 stays zero. R5/R12 are validated skips. R8/R9 hold lanes 02/13.
// One direct slot is LDRB, LDR R11,[R1,R11,LSL #2], SXTAB16 twice
// (rotate by 0 and 8). Sign extension precedes any negation.
#define RAW1 MOVBU.P 1(R2),R11; WORD $0xe791b10b; WORD $0xe688807b; WORD $0xe689947b
#define RAW2 RAW1; RAW1
#define RAW4 RAW2; RAW2
#define RAW8 RAW4; RAW4
#define RAW16 RAW8; RAW8
#define RAW32 RAW16; RAW16
#define RAW64 RAW32; RAW32
#define RAW128 RAW64; RAW64

TEXT ·tritRawARM(SB),NOSPLIT,$0-16
    MOVW $dst+0(FP),R5
    MOVM.IA (R5),[R0-R3]
    MOVW $0,R4
row:
    MOVBU.P 1(R2),R5
    MOVBU.P 1(R2),R12
    MOVW $0,R8
    MOVW $0,R9
    // If the negative skip is bad, HI survives the suppressed CMP.
    // At an ADD to PC the A32 PC already points past the following RET.
    CMP $128,R5
    CMP.LS $128,R12
    WORD $0x908ff205 // ADDLS PC,PC,R5,LSL #4
    RET
    RAW128
    WORD $0xe6148f78 // SSUB16 R8,R4,R8
    WORD $0xe6149f79 // SSUB16 R9,R4,R9
    WORD $0xe08ff20c // ADD PC,PC,R12,LSL #4
    RET
    RAW128
    WORD $0xe6bf6078 // SXTH R6,R8
    WORD $0xe6bf7079 // SXTH R7,R9
    MOVW R8->16,R8
    MOVW R9->16,R9
    MOVM.IA.W [R6-R9],(R0)
    SUB.S $1,R3
    BNE row
    RET
