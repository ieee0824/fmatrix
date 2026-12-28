//go:build arm.6 && armprobe && tilesprobe && biasprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"

// One signed input row per leaf. Negative leaves include +128 when
// the raw value is -128. The initial sum occupies slot 0.
#define SIGN(mask) \
    MOVW.P 4(R2),R5; SHELFHALF; TST $mask,R4; \
    WORD $0x16188f15; WORD $0x16199f17; WORD $0x161c5f75; WORD $0x161c7f77; \
    MOVM.IA.W [R5,R7],(R0)

// Sequentially read A,B,C and append AC,BC,ABC,AB. Keep AB in
// R11:R12 for the final sum instead of reading a ninth input.
#define TRIPLE \
    MOVM.IA.W (R0),[R4-R9]; \
    WORD $0xe614bf16; WORD $0xe615cf17; \
    WORD $0xe6166f18; WORD $0xe6177f19; \
    WORD $0xe6144f18; WORD $0xe6155f19; \
    WORD $0xe6188f1b; WORD $0xe6199f1c; \
    MOVM.IA.W [R4-R9,R11,R12],(R1)

#define DOUBLE \
    MOVM.IA.W (R0),[R4-R7]; WORD $0xe6144f16; WORD $0xe6155f17; \
    MOVM.IA.W [R4,R5],(R1)
#define TWICE \
    MOVM.IA.W (R0),[R4-R9,R11,R12]; \
    WORD $0xe6144f16; WORD $0xe6155f17; \
    WORD $0xe6188f1b; WORD $0xe6199f1c; MOVM.IA.W [R4,R5,R8,R9],(R1)

TEXT ·tilesTableARM(SB),NOSPLIT,$4-16
    MOVW w+0(FP),R1
    ADD $8,R1,R0
    MOVW b+4(FP),R2
    MOVW flip+8(FP),R3
    MOVW shapes+12(FP),R11
    MOVW $16,R14
    MOVW $0,R8
    MOVW $0,R9
    MOVW $0,R12
leaves:
    MOVBU.P 1(R3),R4
    SIGN(1)
    SIGN(2)
    SIGN(4)
    SIGN(8)
    SIGN(16)
    SIGN(32)
    SIGN(64)
    SIGN(128)
    AND $3,R11,R4
    CMP $3,R4
    ADD.EQ $32,R0
    ADD.NE $72,R0
    MOVW R11>>2,R11
    SUB.S $1,R14
    BNE leaves
    MOVM.IA [R8,R9],(R1)

    MOVW R0,R3
    ADD $8,R1,R0
    MOVW shapes+12(FP),R2
more:
    ADD $64,R0,R1
    AND $3,R2,R4
    MOVW R2>>2,R2
    CMP $3,R4
    BEQ four
    CMP $1,R4
    BEQ mid
    BGT first
    TRIPLE
    TRIPLE
    DOUBLE
    B next
mid:
    TRIPLE
    DOUBLE
    TRIPLE
    B next
first:
    DOUBLE
    TRIPLE
    TRIPLE
    B next
four:
    TWICE
    TWICE
next:
    MOVW R1,R0
    CMP R3,R0
    BNE more
    RET
