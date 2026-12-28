//go:build arm.6 && !purego && (!armprobe || (lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "textflag.h"

// R1 consumes 128 contiguous input bytes per row. UADD8 wraps -1
// to 0 and maps +1 to 2. Keep all unexpected bits in R3 *before*
// either shifting or combining. The last BIC masks the valid 2s.
// WORD encodings: UADD8 R6,R6,R4 and UADD8 R7,R7,R4.
#define NEXT \
    MOVM.IA.W (R1),[R6,R7]; \
    WORD $0xe6566f94; WORD $0xe6577f94; \
    ORR R6,R3; ORR R7,R3

// Positions of the four signs within a register start at 1,9,17,25.
// After the first eight shifts only two bit exchanges are needed.
#define TAKE \
    NEXT; MOVW R6>>1,R5; ORR R7<<3,R5; \
    NEXT; ORR R6,R5; ORR R7<<4,R5; \
    NEXT; ORR R6<<1,R5; ORR R7<<5,R5; \
    NEXT; ORR R6<<2,R5; ORR R7<<6,R5; \
    EOR R5>>7,R5,R6; AND R8,R6; EOR R6,R5; EOR R6<<7,R5; \
    EOR R5>>14,R5,R6; AND R9,R6; EOR R6,R5; EOR R6<<14,R5

#define RANK \
    AND R5>>1,R11,R6; EOR R6,R5; \
    AND R5>>2,R12,R6; EOR R6,R5; \
    AND R5>>4,R14,R6; EOR R6,R5

#define SINGLE TAKE; MOVW.P R5,4(R0)
#define DOUBLE TAKE; RANK
// STR R5,[R0],R2. R2 is one plane of m words.
#define QUAD TAKE; RANK; MOVW $0xfc0fc07f,R6; EOR R6,R5; WORD $0xe6805002

TEXT ·signLanesARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW a+4(FP),R1
    MOVW m+8(FP),R2
    ADD R2<<7,R1,R6
    MOVW R6,limit-4(SP)
    MOVW $0,R3
    MOVW $0x01010101,R4
    MOVW $0x00aa00aa,R8
    MOVW $0x0000cccc,R9
    MOVW layout+12(FP),R6
    CMP $1,R6
    BEQ doubles
    BHI quads
rows:
    SINGLE; SINGLE; SINGLE; SINGLE
    MOVW limit-4(SP),R6
    CMP R6,R1
    BNE rows
    B finish

doubles:
    MOVW R2<<3,R2
    MOVW $0x7df7bdef,R11
    MOVW $0x3cf39ce7,R12
    MOVW $0x0c308421,R14
pairRows:
    DOUBLE; MOVW.P R5,4(R0)
    DOUBLE; MOVW.P R5,4(R0)
    ADD R2,R0
    DOUBLE; MOVW R5,-8(R0)
    DOUBLE; MOVW R5,-4(R0)
    SUB R2,R0
    MOVW limit-4(SP),R6
    CMP R6,R1
    BNE pairRows
    B finish

quads:
    MOVW R2<<2,R2
    MOVW $0x7df7dfbf,R11
    MOVW $0x3cf3cf9f,R12
    MOVW $0x0c30c387,R14
quadRows:
    QUAD; QUAD; QUAD; QUAD
    SUB R2<<2,R0
    ADD $4,R0
    MOVW limit-4(SP),R6
    CMP R6,R1
    BNE quadRows
finish:
    BIC R4<<1,R3
    MOVW R3,ret+16(FP)
    RET
