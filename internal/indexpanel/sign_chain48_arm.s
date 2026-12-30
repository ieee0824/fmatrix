//go:build arm.6 && !purego && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "sign_shift48_kernel.h"
#define GAP 1008

// All eight 6-bit tables have a common endpoint with the next,
// except for the last. R11:R12 holds the previous rank 63, which
// is also rank 0 here. The table shift is this value + sum(B).
// Accumulate its negative in two pairs of independent halfwords.
#define LINK \
    LOW3; EXTRA(12); EXTRA(16); EXTRA(20); \
    ADD16(8,8,11); MOVW dx-4(SP),R14; SUB16(14,14,8); MOVW R14,dx-4(SP); \
    ADD16(9,9,12); MOVW dy-8(SP),R14; SUB16(14,14,9); MOVW R14,dy-8(SP)

// Rank 0 is already in memory. Store rank 1 alone, then ordinary
// consecutive pairs through rank 63.
#define G63 \
    ADD16(11,11,2); ADD16(12,12,3); MOVM.IA.W [R11,R12],(R0); \
    PLUS1; MINUS0; PLUS2; PLUS0; MINUS1; MINUS0; \
    HIGHPLUS(12); STRIP(MINUS2); HIGHPLUS(16); H16; HIGHPLUS(20); H32

TEXT ·signChain48ARM(SB),NOSPLIT,$20-20
    MOVW b+8(FP),R1
    MOVW $0,R3
    MOVW R3,dx-4(SP)
    MOVW R3,dy-8(SP)
wide:
    MOVW R3,phase-12(SP)
    MOVW w+12(FP),R0
    ADD $192,R1,R14
    MOVW R14,end-20(SP)
    MOVW $0,R11
    MOVW $0,R12
    MOVM.IA.W [R11,R12],(R0)
chain:
    LINK; G63; ADD $24,R1
    MOVW end-20(SP),R14
    CMP R14,R1
    BNE chain
#include "sign_shift48_read.h"
