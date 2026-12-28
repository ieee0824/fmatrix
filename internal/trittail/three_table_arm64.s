//go:build !purego && !armprobe

#include "textflag.h"

// The stride of the table stays eight bytes. Expand each triple once
// for the existing four-lane builders. The fourth lane is never emitted.
TEXT ·padThree(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD k+16(FP),R2
    VMOVI $0,V3.B16
    CMP $8,R2
    BLO scalar
    CMP $16,R2
    BLO half
bulk:
    VLD3.P 48(R1),[V0.B16,V1.B16,V2.B16]
    VST4.P [V0.B16,V1.B16,V2.B16,V3.B16],64(R0)
    SUB $16,R2
    CMP $16,R2
    BHS bulk
    CBZ R2,done
    CMP $8,R2
    BLO last
half:
    VLD3.P 24(R1),[V0.B8,V1.B8,V2.B8]
    VST4.P [V0.B8,V1.B8,V2.B8,V3.B8],32(R0)
    SUBS $8,R2
    BEQ done
last:
    // R2 in 1..7. A preceding vector has already consumed >=8 rows.
    // Back up only far enough for a full last packet in both arrays.
    SUB $8,R2
    ADD R2<<1,R1
    ADD R2,R1
    ADD R2<<2,R0
    VLD3 (R1),[V0.B8,V1.B8,V2.B8]
    VST4 [V0.B8,V1.B8,V2.B8,V3.B8],(R0)
    RET
scalar:
    MOVHU (R1),R3
    MOVBU 2(R1),R4
    ADD $3,R1
    ORR R4<<16,R3
    MOVW.P R3,4(R0)
    SUBS $1,R2
    BNE scalar
done:
    RET

// Non-final passes use scan. Here an intermediate row occupies 8 B,
// a final row 12 B. Read the partial before writing any final lanes.
#define FIRST MOVBU.P 1(R2),R12; FMOVD (R3)(R12<<3),F0
#define PAIR \
    MOVBU 1(R2),R13; MOVBU.P 2(R2),R12; \
    FMOVD (R10)(R13<<3),F1; FMOVD (R3)(R12<<3),F0; VADD V1.H4,V0.H4,V0.H4
#define TRIPLE \
    MOVBU 1(R2),R13; MOVBU 2(R2),R14; MOVBU.P 3(R2),R12; \
    FMOVD (R10)(R13<<3),F1; FMOVD (R11)(R14<<3),F2; FMOVD (R3)(R12<<3),F0; \
    VADD V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define FOUR TRIPLE; MOVBU.P 1(R2),R12; FMOVD (R8)(R12<<3),F1; VADD V1.H4,V0.H4,V0.H4
#define FIVE \
    TRIPLE; MOVBU 1(R2),R13; MOVBU.P 2(R2),R12; \
    FMOVD (R8)(R13<<3),F1; FMOVD (R8)(R12<<3),F2; \
    VADD V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define SIX \
    MOVBU 1(R2),R13; MOVBU 2(R2),R14; MOVBU 3(R2),R15; \
    MOVBU 4(R2),R19; MOVBU 5(R2),R20; MOVBU.P 6(R2),R12; \
    FMOVD (R3)(R13<<3),F1; FMOVD (R3)(R14<<3),F2; FMOVD (R8)(R15<<3),F3; \
    FMOVD (R8)(R19<<3),F4; FMOVD (R8)(R20<<3),F5; FMOVD (R3)(R12<<3),F0; \
    VADD V2.H4,V1.H4,V1.H4; VADD V4.H4,V3.H4,V3.H4; VADD V5.H4,V0.H4,V0.H4; \
    VADD V3.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define SEVEN SIX; MOVBU.P 1(R2),R12; FMOVD (R9)(R12<<3),F1; VADD V1.H4,V0.H4,V0.H4
#define EXTRA(base) \
    MOVBU.P 1(R2),R12; AND $15,R12,R13; LSR $4,R12,R14; \
    FMOVD (base)(R13<<3),F1; FMOVD (base)(R14<<3),F2; \
    VSUB V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define STORE VSXTL V0.H4,V0.S4; FMOVD.P F0,8(R0); VST1.P V0.S[2],4(R0)
#define ADDOLD FMOVD.P 8(R1),F7; VADD V7.H4,V0.H4,V0.H4
#define FINISH(load,done,tail) \
    TBZ $0,R6,done; \
tail: \
    load; ADDOLD; STORE; SUBS $1,R4; BNE tail; RET; \
done: \
    load; STORE; SUBS $1,R4; BNE done; RET
#define X1 FIRST; EXTRA(R7)
#define X2 PAIR; EXTRA(R7)
#define X3 TRIPLE; EXTRA(R7)
#define X6 SIX; EXTRA(R7)

TEXT ·finishThree(SB),NOSPLIT,$0-64
    MOVD dst+0(FP),R0
    MOVD prev+8(FP),R1
    MOVD src+16(FP),R2
    MOVD table+24(FP),R3
    MOVD m+32(FP),R4
    MOVD count+40(FP),R5
    MOVD flags+48(FP),R6
    MOVD extra+56(FP),R7
    ADD $1928,R3,R8
    ADD $3856,R3,R9
    MOVD R3,R10
    MOVD R3,R11
    TBZ $2,R6,choose
    ADD $1944,R3,R10
    ADD $3888,R3,R11
choose:
    CBNZ R7,mixed
    CMP $3,R5
    BEQ three
    CMP $6,R5
    BEQ six
    CMP $1,R5
    BEQ one
    CMP $2,R5
    BEQ two
    CMP $4,R5
    BEQ four
    CMP $5,R5
    BEQ five
    FINISH(SEVEN,done7,tail7)
one:
    FINISH(FIRST,done1,tail1)
two:
    FINISH(PAIR,done2,tail2)
three:
    FINISH(TRIPLE,done3,tail3)
four:
    FINISH(FOUR,done4,tail4)
five:
    FINISH(FIVE,done5,tail5)
six:
    FINISH(SIX,done6,tail6)
mixed:
    ADD R7<<3,R3,R7
    CMP $3,R5
    BEQ x3
    CMP $6,R5
    BEQ x6
    CMP $1,R5
    BEQ x1
    FINISH(X2,xdone2,xtail2)
x1:
    FINISH(X1,xdone1,xtail1)
x3:
    FINISH(X3,xdone3,xtail3)
x6:
    FINISH(X6,xdone6,xtail6)
