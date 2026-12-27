//go:build !armprobe && !purego

#include "textflag.h"

// Straight-line groups. Read exactly four bytes from a raw column,
// even at the end of B. Only the low four halfwords are stored.
// SADDW V0.8H,V0.8H,V1.8B, SSUBW, SSUBL V0.8H,V4.8B,V1.8B.
#define LPLUS WORD $0x0e211000
#define LMINUS WORD $0x0e213000
#define LNEG WORD $0x0e212080
#define LPAIR MOVBU (R2),R5; MOVBU 1(R2),R6; ADD $2,R2
#define LRAW LPAIR; FMOVS (R1)(R6<<2),F1
#define LINC LRAW; FMOVD (R0)(R5<<3),F0
#define LWRITE FMOVD F0,(R0)(R5<<3); SUBS $1,R4
#define LBASE MOVBU.P 1(R2),R6; FMOVS (R1)(R6<<2),F1; LPLUS; SUBS $1,R4

TEXT ·liveBuildARM64(SB),NOSPLIT,$0-24
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD code+16(FP),R3
    ADD $11,R3,R2
    VEOR V4.B16,V4.B16,V4.B16
    MOVD ZR,0(R0)
    MOVD ZR,1024(R0)
    MOVBU 1(R3),R4
    CBZ R4,negatives
positive:
    LRAW
    VSXTL V1.B8,V0.H8
    LWRITE
    BNE positive
negatives:
    MOVBU 2(R3),R4
    CBZ R4,pluses
negative:
    LRAW
    LNEG
    LWRITE
    BNE negative
pluses:
    MOVBU 3(R3),R4
    CBZ R4,minuses
plus:
    LINC
    LPLUS
    LWRITE
    BNE plus
minuses:
    MOVBU 4(R3),R4
    CBZ R4,links
minus:
    LINC
    LMINUS
    LWRITE
    BNE minus
links:
    MOVBU 5(R3),R4
    CBZ R4,mirrors
link:
    LPAIR
    FMOVD (R0)(R5<<3),F0
    FMOVD (R0)(R6<<3),F1
    VADD V1.H4,V0.H4,V0.H4
    LWRITE
    BNE link
mirrors:
    MOVBU 6(R3),R4
    CBZ R4,bases
mirror:
    MOVBU.P 1(R2),R6
    EOR $128,R6,R5
    FMOVD (R0)(R6<<3),F1
    VSUB V1.H4,V4.H4,V0.H4
    LWRITE
    BNE mirror
bases:
    MOVBU 7(R3),R4
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R4,base1
sum0:
    LBASE
    BNE sum0
base1:
    FMOVD F0,2048(R0)
    MOVBU 8(R3),R4
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R4,finish
sum1:
    LBASE
    BNE sum1
finish:
    FMOVD F0,2056(R0)
    RET

// Fixed rows have a common constant. VADD can wrap within a halfword.
// The residual A-K before SADDL has coefficients in {-1,0,1}, hence
// is in [-16384,16384]. The second row is independent of the first.
#define LROW \
    FMOVD (R2)(R5<<3),F0; FMOVD (R2)(R6<<3),F1; VADD V1.H4,V0.H4,V0.H4
#define LWIDEN WORD $0x0e620000
#define LSAVE LWIDEN; FMOVQ.P F0,16(R0); SUBS $1,R3
#define LTERM MOVBU.P 1(R1),R5; FMOVD (R2)(R5<<3),F1; VADD V1.H4,V0.H4,V0.H4

TEXT ·liveRowsARM64(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD rows+8(FP),R1
    MOVD w+16(FP),R2
    MOVD n+24(FP),R3
    MOVD width+32(FP),R4
    FMOVD 2048(R2),F2
    CBZ R4,variable
    CMP $3,R4
    BEQ three
    TBZ $0,R3,two
    MOVBU (R1),R5
    MOVBU 1(R1),R6
    ADD $2,R1
    LROW
    LSAVE
    BEQ done
two:
    MOVBU (R1),R5
    MOVBU 1(R1),R6
    MOVBU 2(R1),R7
    MOVBU 3(R1),R8
    ADD $4,R1
    FMOVD (R2)(R5<<3),F0
    FMOVD (R2)(R6<<3),F1
    FMOVD (R2)(R7<<3),F3
    FMOVD (R2)(R8<<3),F4
    VADD V1.H4,V0.H4,V0.H4
    VADD V4.H4,V3.H4,V3.H4
    LWIDEN
    WORD $0x0e620063
    FMOVQ F0,(R0)
    FMOVQ F3,16(R0)
    ADD $32,R0
    SUBS $2,R3
    BNE two
done:
    RET
three:
    MOVBU (R1),R5
    MOVBU 1(R1),R6
    MOVBU 2(R1),R7
    ADD $3,R1
    LROW
    FMOVD (R2)(R7<<3),F3
    VADD V3.H4,V0.H4,V0.H4
    LSAVE
    BNE three
    RET
variable:
    MOVBU.P 1(R1),R4
    AND $127,R4,R4
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R4,store
terms:
    LTERM
    SUBS $1,R4
    BNE terms
store:
    LSAVE
    BNE variable
    RET
