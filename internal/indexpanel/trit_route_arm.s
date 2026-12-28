//go:build arm.6 && !purego && (!armprobe || tritprobe)

#include "textflag.h"

// R0 dst, R1 next position, R2 table, R3 descending jump bytes.
// R4 points to the prefetched offset in R14. After the final term this
// points to the final *position*, which always exists, even if T == 0.
// R11,R12 keep the previous signed halfword pairs (0,2) and (1,3).
// No read of dst. R10 is g. Save LR once and use it for the prefetch.
#define SLOT WORD $0xe18260de; MOVHU.W -2(R4),R14; WORD $0xe61bbf16; WORD $0xe61ccf17
#define S2 SLOT; SLOT
#define S4 S2; S2
#define S8 S4; S4
#define S16 S8; S8
#define S32 S16; S16
#define S64 S32; S32
// Keep bits 0..12 as a byte address scaled by 16. C takes bit 13.
#define WRITE MOVW.S R5<<19,R5; ADD R5>>15,R0,R5; MOVM.IA [R6-R9],(R5)

TEXT ·tritRouteARM(SB),NOSPLIT,$4-20
    MOVW $dst+0(FP),R5
    MOVM.IA (R5),[R0-R4]
    ADD R1,R3
    SUB R4,R3,R4
    MOVHU.W -2(R4),R14
row:
    MOVHU.P 2(R1),R5
    MOVBU.W -1(R3),R8
    // C = negate, NE = reset. For an actual negation R6 is zero.
    // SSUB16 does not alter NZCV. Reset wins if both flags are set.
    MOVW.S R5>>15,R6
    WORD $0x2616bf7b // SSUB16CS R11,R6,R11
    WORD $0x2616cf7c // SSUB16CS R12,R6,R12
    MOVW.NE $0,R11
    MOVW.NE $0,R12
    CMP $128,R8
    WORD $0x908ff208 // ADDLS PC,PC,R8,LSL #4
    RET              // invalid skip, before any table load
    S64; S64
    WORD $0xe6bf607b // SXTH R6,R11
    WORD $0xe6bf707c // SXTH R7,R12
    MOVW R11->16,R8
    MOVW R12->16,R9
    WRITE
    BCC next
copies:
    MOVHU.P 2(R1),R5
    WRITE
    BCS copies
next:
    // R1 == R4 still leaves one position if no terms remain.
    CMP R4,R1
    BLS row
    RET
