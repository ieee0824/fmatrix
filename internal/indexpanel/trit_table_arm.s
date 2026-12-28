//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// R0 output, R1 input, R2-R9 and R11-R12 data. The frame preserves
// R14 so it can supply zero for SSUB16. R10 is reserved for g.
// SXTB16 ROR #8 must precede the in-place SXTB16 of the even lanes.
#define UNPACK4 \
    WORD $0xe68f3472; WORD $0xe68f5474; WORD $0xe68f7476; WORD $0xe68f9478; \
    WORD $0xe68f2072; WORD $0xe68f4074; WORD $0xe68f6076; WORD $0xe68f8078
#define POS5 \
    MOVM.IA.W (R1),[R2,R4,R6,R8,R11]; WORD $0xe68f3472; WORD $0xe68f5474; \
    WORD $0xe68f7476; WORD $0xe68f9478; WORD $0xe68fc47b; WORD $0xe68f2072; \
    WORD $0xe68f4074; WORD $0xe68f6076; WORD $0xe68f8078; WORD $0xe68fb07b; \
    MOVM.IA.W [R2-R9,R11,R12],(R0)
#define POS20 POS5; POS5; POS5; POS5

// Expand two rows into R2:R3 and R6:R7. Compute the other value
// in R4:R5 and R8:R9, then store the two records together.
#define FIRST2 \
    MOVM.IA.W (R1),[R2,R6,R11,R12]; \
    WORD $0xe68f3472; WORD $0xe68f7476; WORD $0xe68f2072; WORD $0xe68f6076
#define LAST2 \
    WORD $0xe68f347b; WORD $0xe68f747c; WORD $0xe68f207b; WORD $0xe68f607c
#define NEG \
    WORD $0xe61e5f73; WORD $0xe61e9f77; WORD $0xe61e4f72; WORD $0xe61e8f76; \
    MOVM.IA.W [R2-R9],(R0)
#define TWICE \
    WORD $0xe6135f13; WORD $0xe6179f17; WORD $0xe6124f12; WORD $0xe6168f16; \
    MOVM.IA.W [R2-R9],(R0)
#define SIGN4 FIRST2; NEG; LAST2; NEG
#define SIGN16 SIGN4; SIGN4; SIGN4; SIGN4
#define MAG4 FIRST2; TWICE; LAST2; TWICE
#define MAG16 MAG4; MAG4; MAG4; MAG4

// Rows from R2, R11, R12. The four slots are +B,-B,+2B,-2B.
// Halfword additions double each lane independently even for -128.
#define WIDE \
    WORD $0xe61e5f73; WORD $0xe61e4f72; WORD $0xe6137f13; WORD $0xe6126f12; \
    WORD $0xe6159f15; WORD $0xe6148f14; MOVM.IA.W [R2-R9],(R0)
#define WIDE2 \
    WORD $0xe68f3472; WORD $0xe68f2072; WIDE; \
    WORD $0xe68f347b; WORD $0xe68f207b; WIDE
#define WIDE3 \
    MOVM.IA.W (R1),[R2,R11,R12]; WIDE2; WORD $0xe68f347c; WORD $0xe68f207c; WIDE
#define WIDE12 WIDE3; WIDE3; WIDE3; WIDE3

TEXT ·tritTableARM(SB),NOSPLIT,$4-12
    MOVW $table+0(FP),R3
    MOVM.IA (R3),[R0-R2]
    CMP $3,R2
    WORD $0x908ff102 // ADDLS PC,PC,R2,LSL #2. Other modes fall through.
    RET
    B pos
    B sign
    B wide
    B mag

pos:
    POS20; POS20; POS20
    POS20; POS20; POS20
    MOVM.IA.W (R1),[R2,R4,R6,R8]
    UNPACK4
    MOVM.IA.W [R2-R9],(R0)
    MOVM.IA.W (R1),[R2,R4,R6,R8]
    UNPACK4
    MOVM.IA.W [R2-R9],(R0)
    RET
sign:
    MOVW $0,R14
    SIGN16; SIGN16; SIGN16; SIGN16
    SIGN16; SIGN16; SIGN16; SIGN16
    RET
wide:
    MOVW $0,R14
    WIDE12; WIDE12; WIDE12; WIDE12; WIDE12
    WIDE12; WIDE12; WIDE12; WIDE12; WIDE12
    WIDE3; WIDE3
    MOVM.IA.W (R1),[R2,R11]
    WIDE2
    RET
mag:
    MAG16; MAG16; MAG16; MAG16
    MAG16; MAG16; MAG16; MAG16
    RET
