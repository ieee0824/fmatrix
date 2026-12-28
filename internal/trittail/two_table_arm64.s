//go:build !purego && !armprobe

#include "textflag.h"

// Two signed halfwords per slot. Keep the first eight entries in
// V0 and V4. All right loads span exactly one two-byte row.
#define INPUT(v) VLD1R.P 2(R1),[v.H8]; VSXTL v.B8,v.H8
#define WRITE9(op,z) \
    op z.H8,V0.H8,V22.H8; op z.H8,V4.H8,V23.H8; op z.H4,V8.H4,V24.H4; \
    FSTPQ.P (F22,F23),32(R0); FMOVS.P F24,4(R0)
#define WRITE27(z) \
    VADD V9.H8,z.H8,V12.H8; VSUB V9.H8,z.H8,V13.H8; \
    WRITE9(VADD,z); WRITE9(VADD,V12); WRITE9(VADD,V13)

TEXT ·makeTwoTernary(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    VMOVI $0,V0.B16
    INPUT(V1)
    VSUB V1.H4,V0.H4,V2.H4
    CMP $1,R2
    BEQ justThree
    INPUT(V3)
    VADD V1.H4,V3.H4,V4.H4
    VSUB V1.H4,V3.H4,V5.H4
    VSUB V3.H4,V0.H4,V6.H4
    VSUB V3.H4,V1.H4,V7.H4
    VSUB V4.H4,V0.H4,V8.H4
    VZIP1 V1.S4,V0.S4,V0.S4
    VZIP1 V3.S4,V2.S4,V2.S4
    VZIP1 V5.S4,V4.S4,V4.S4
    VZIP1 V7.S4,V6.S4,V6.S4
    VZIP1 V2.D2,V0.D2,V0.D2
    VZIP1 V6.D2,V4.D2,V4.D2
    FSTPQ.P (F0,F4),32(R0)
    FMOVS.P F8,4(R0)
    CMP $2,R2
    BEQ built
    INPUT(V9)
    WRITE9(VADD,V9)
    WRITE9(VSUB,V9)
    CMP $3,R2
    BEQ built
    INPUT(V10)
    VMOVI $0,V16.B16
    VSUB V10.H8,V16.H8,V17.H8
    WRITE27(V10)
    WRITE27(V17)
    CMP $4,R2
    BEQ built
    INPUT(V11)
    VADD V10.H8,V11.H8,V14.H8
    VSUB V10.H8,V11.H8,V15.H8
    WRITE27(V11)
    WRITE27(V14)
    WRITE27(V15)
    VSUB V11.H8,V16.H8,V11.H8
    VADD V10.H8,V11.H8,V14.H8
    VSUB V10.H8,V11.H8,V15.H8
    WRITE27(V11)
    WRITE27(V14)
    WRITE27(V15)
built:
    RET
justThree:
    FMOVS F0,(R0)
    FMOVS F1,4(R0)
    FMOVS F2,8(R0)
    RET

// Only widths three and four can exhaust the ternary capacity
// while leaving room for the shared binary tail. Preserve slot zero.
TEXT ·makeTwoExtra(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    FMOVS (R0),F0
    INPUT(V1)
    VADD V0.H4,V1.H4,V1.H4
    FMOVS F1,4(R0)
    VZIP1 V1.S4,V0.S4,V0.S4
    INPUT(V2)
    VADD V2.H4,V0.H4,V2.H4
    FMOVD F2,8(R0)
    VZIP1 V2.D2,V0.D2,V0.D2
    INPUT(V4)
    VADD V4.H8,V0.H8,V1.H8
    FMOVQ F1,16(R0)
    CMP $3,R2
    BEQ extraDone
    INPUT(V8)
    VADD V8.H8,V0.H8,V2.H8
    VADD V8.H8,V1.H8,V3.H8
    FSTPQ (F2,F3),32(R0)
extraDone:
    RET

// R0 final output, R1 partial sums, R2 packed A, R3 table. R6 bit 0
// requests the partial read; bit 1 the final write. R8/R9 cover groups
// 4..6 and 7. R10/R11 select banks for groups 2 and 3.
#define FIRST MOVBU.P 1(R2),R12; FMOVS (R3)(R12<<2),F0
#define PAIR \
    MOVBU 1(R2),R13; MOVBU.P 2(R2),R12; \
    FMOVS (R10)(R13<<2),F1; FMOVS (R3)(R12<<2),F0; VADD V1.H4,V0.H4,V0.H4
#define TRIPLE \
    MOVBU 1(R2),R13; MOVBU 2(R2),R14; MOVBU.P 3(R2),R12; \
    FMOVS (R10)(R13<<2),F1; FMOVS (R11)(R14<<2),F2; FMOVS (R3)(R12<<2),F0; \
    VADD V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define FOUR TRIPLE; MOVBU.P 1(R2),R12; FMOVS (R8)(R12<<2),F1; VADD V1.H4,V0.H4,V0.H4
#define FIVE \
    TRIPLE; MOVBU 1(R2),R13; MOVBU.P 2(R2),R12; \
    FMOVS (R8)(R13<<2),F1; FMOVS (R8)(R12<<2),F2; \
    VADD V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define SIX \
    MOVBU 1(R2),R13; MOVBU 2(R2),R14; MOVBU 3(R2),R15; \
    MOVBU 4(R2),R19; MOVBU 5(R2),R20; MOVBU.P 6(R2),R12; \
    FMOVS (R3)(R13<<2),F1; FMOVS (R3)(R14<<2),F2; FMOVS (R8)(R15<<2),F3; \
    FMOVS (R8)(R19<<2),F4; FMOVS (R8)(R20<<2),F5; FMOVS (R3)(R12<<2),F0; \
    VADD V2.H4,V1.H4,V1.H4; VADD V4.H4,V3.H4,V3.H4; VADD V5.H4,V0.H4,V0.H4; \
    VADD V3.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define SEVEN SIX; MOVBU.P 1(R2),R12; FMOVS (R9)(R12<<2),F1; VADD V1.H4,V0.H4,V0.H4
#define EXTRA(base) \
    MOVBU.P 1(R2),R12; AND $15,R12,R13; LSR $4,R12,R14; \
    FMOVS (base)(R13<<2),F1; FMOVS (base)(R14<<2),F2; \
    VSUB V2.H4,V1.H4,V1.H4; VADD V1.H4,V0.H4,V0.H4
#define STORE VSXTL V0.H4,V0.S4; FMOVD.P F0,8(R0)
#define ADDOLD FMOVS.P 4(R1),F7; VADD V7.H4,V0.H4,V0.H4
#define FINISH(load,done,tail) \
    TBZ $0,R6,done; \
tail: \
    load; ADDOLD; STORE; SUBS $1,R4; BNE tail; RET; \
done: \
    load; STORE; SUBS $1,R4; BNE done; RET
#define PASS(load,first,later,final,done,tail) \
    TBNZ $1,R6,final; TBNZ $0,R6,later; \
first: \
    load; FMOVS.P F0,4(R1); SUBS $1,R4; BNE first; RET; \
later: \
    load; FMOVS (R1),F7; VADD V7.H4,V0.H4,V0.H4; FMOVS.P F0,4(R1); SUBS $1,R4; BNE later; RET; \
final: \
    FINISH(load,done,tail)
#define X1 FIRST; EXTRA(R7)
#define X2 PAIR; EXTRA(R7)
#define X3 TRIPLE; EXTRA(R7)
#define X6 SIX; EXTRA(R7)

TEXT ·scanTwo(SB),NOSPLIT,$0-64
    MOVD dst+0(FP),R0
    MOVD prev+8(FP),R1
    MOVD src+16(FP),R2
    MOVD table+24(FP),R3
    MOVD m+32(FP),R4
    MOVD count+40(FP),R5
    MOVD flags+48(FP),R6
    MOVD extra+56(FP),R7
    ADD $964,R3,R8
    ADD $1928,R3,R9
    MOVD R3,R10
    MOVD R3,R11
    TBZ $2,R6,choose
    ADD $972,R3,R10
    ADD $1944,R3,R11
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
    PASS(FIRST,first1,later1,final1,done1,tail1)
two:
    PASS(PAIR,first2,later2,final2,done2,tail2)
three:
    PASS(TRIPLE,first3,later3,final3,done3,tail3)
four:
    FINISH(FOUR,done4,tail4)
five:
    FINISH(FIVE,done5,tail5)
six:
    PASS(SIX,first6,later6,final6,done6,tail6)
mixed:
    ADD R7<<2,R3,R7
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
