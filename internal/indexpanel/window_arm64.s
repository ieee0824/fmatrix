//go:build !armprobe && !purego

#include "textflag.h"

// One vector holds two successive windows. Each of the first two
// windows uses 12 disjoint distance-one pairs. Moving two positions
// replaces one pair in each lane. Wrap the entering stream after 52.
TEXT ·winSums(SB),NOSPLIT,$0-16
    MOVD out+0(FP),R0
    MOVD pairs+8(FP),R1
    MOVD R1,R2
    VEOR V0.B16,V0.B16,V0.B16
    MOVD $12,R4
first:
    VLD1.P 16(R2),[V1.H8]
    VADD V1.H8,V0.H8,V0.H8
    SUBS $1,R4
    BNE first
    VST1.P [V0.H8],16(R0)
    MOVD R1,R3
    MOVD $52,R4
#define SHIFT \
    VLD1.P 16(R1),[V1.H8]; VLD1.P 16(R2),[V2.H8]; \
    VSUB V1.H8,V2.H8,V1.H8; VADD V1.H8,V0.H8,V0.H8; \
    VST1.P [V0.H8],16(R0)
advance:
    SHIFT
    SHIFT
    SHIFT
    SHIFT
    SUBS $4,R4
    BNE advance
    MOVD R3,R2
    MOVD $11,R4
wrap:
    SHIFT
    SUBS $1,R4
    BNE wrap
    RET

// R16 points to 128 window sums. R2 points to 15 distance bands.
// SSUBL widens the final difference to the four int32 results.
#define OUTPUT \
    VADD V2.H4,V1.H4,V1.H4; VADD V4.H4,V3.H4,V3.H4; \
    VADD V3.H4,V1.H4,V1.H4; WORD $0x0e612000; VST1.P [V0.S4],16(R0)
#define FIVE(word) \
    AND $127,word,R6; UBFX $7,word,$11,R7; UBFX $18,word,$10,R8; \
    UBFX $28,word,$10,R9; UBFX $38,word,$10,R10; \
    FMOVD (R16)(R6<<3),F0; FMOVD (R2)(R7<<3),F1; \
    FMOVD (R2)(R8<<3),F2; FMOVD (R2)(R9<<3),F3; FMOVD (R2)(R10<<3),F4; OUTPUT
#define POP(reg) \
    CLZW R4,reg; LSR reg,R17,R11; BIC R11,R4
#define HOLES(vec) \
    POP(R6); POP(R7); SUB R6,R7,R7; ADD R6,R12,R13; AND $127,R13; \
    ADD R7<<7,R13,R13; FMOVD (R2)(R13<<3),vec

TEXT ·winRows(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD codes+8(FP),R1
    MOVD table+16(FP),R2
    MOVD rows+24(FP),R3
    MOVD stride+32(FP),R4
    ADD $15360,R2,R16
    CMP $3,R4
    BLT mask
    BGT padded
    LSR $1,R3,R14
    CBZ R14,tail
six:
    MOVD 4(R1),R5
    MOVD.P 12(R1),R4
    LSR $16,R5,R5
    FIVE(R4)
    FIVE(R5)
    SUBS $1,R14
    BNE six
tail:
    TBZ $0,R3,done
    MOVWU (R1),R4
    MOVHU 4(R1),R5
    ORR R5<<32,R4,R4
    FIVE(R4)
done:
    RET
padded:
    MOVD.P 8(R1),R4
    FIVE(R4)
    SUBS $1,R3
    BNE padded
    RET
mask:
    MOVD $0x80000000,R17
    SUB $1024,R2
four:
    MOVWU.P 4(R1),R4
    AND $127,R4,R12
    FMOVD (R16)(R12<<3),F0
    HOLES(F1)
    HOLES(F2)
    HOLES(F3)
    HOLES(F4)
    OUTPUT
    SUBS $1,R3
    BNE four
    RET
