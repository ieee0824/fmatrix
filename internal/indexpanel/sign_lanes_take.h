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
