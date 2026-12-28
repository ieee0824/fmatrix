//go:build !purego && !armprobe

#include "textflag.h"

// Each entry has four signed halfwords. V0,V2,V4,V6 keep the first eight
// entries in pairs; V8 keeps the ninth. Never load a fifth right byte.
#define INPUT(at,f,v) FMOVS at(R1),f; VSXTL v.B8,v.H8
#define BROADCAST(at,f,v) INPUT(at,f,v); VZIP1 v.D2,v.D2,v.D2
#define WRITE9(op,z) \
    op z.H8,V0.H8,V22.H8; op z.H8,V2.H8,V23.H8; op z.H8,V4.H8,V24.H8; \
    op z.H8,V6.H8,V25.H8; op z.H4,V8.H4,V26.H4; \
    FSTPQ.P (F22,F23),32(R0); FSTPQ.P (F24,F25),32(R0); FMOVD.P F26,8(R0)
#define WRITE27(z) \
    VADD V9.H8,z.H8,V12.H8; VSUB V9.H8,z.H8,V13.H8; \
    WRITE9(VADD,z); WRITE9(VADD,V12); WRITE9(VADD,V13)

TEXT ·makeTernary(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    VMOVI $0,V0.B16
    INPUT(0,F1,V1)
    VSUB V1.H4,V0.H4,V2.H4
    CMP $1,R2
    BEQ justThree
    INPUT(4,F3,V3)
    VADD V1.H4,V3.H4,V4.H4
    VSUB V1.H4,V3.H4,V5.H4
    VSUB V3.H4,V0.H4,V6.H4
    VSUB V3.H4,V1.H4,V7.H4
    VSUB V4.H4,V0.H4,V8.H4
    VZIP1 V1.D2,V0.D2,V0.D2
    VZIP1 V3.D2,V2.D2,V2.D2
    VZIP1 V5.D2,V4.D2,V4.D2
    VZIP1 V7.D2,V6.D2,V6.D2
    FSTPQ.P (F0,F2),32(R0)
    FSTPQ.P (F4,F6),32(R0)
    FMOVD.P F8,8(R0)
    CMP $2,R2
    BEQ built
    BROADCAST(8,F9,V9)
    WRITE9(VADD,V9)
    WRITE9(VSUB,V9)
    CMP $3,R2
    BEQ built
    BROADCAST(12,F10,V10)
    VMOVI $0,V16.B16
    VSUB V10.H8,V16.H8,V17.H8
    WRITE27(V10)
    WRITE27(V17)
    CMP $4,R2
    BEQ built
    BROADCAST(16,F11,V11)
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
    FSTPD (F0,F1),(R0)
    FMOVD F2,16(R0)
    RET

// In a shared table the first vector is already the last item of the
// preceding table. Preserve it and add it to every binary subset below.
TEXT ·makeSubsets(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    MOVD shared+24(FP),R3
    INPUT(0,F1,V1)
    VMOVI $0,V0.B16
    CBZ R3,plain
    FMOVD (R0),F0
    VADD V0.H4,V1.H4,V1.H4
    FMOVD F1,8(R0)
    B pair
plain:
    FSTPD (F0,F1),(R0)
pair:
    CMP $1,R2
    BEQ made
    VZIP1 V1.D2,V0.D2,V0.D2
    BROADCAST(4,F2,V2)
    VADD V2.H8,V0.H8,V1.H8
    FMOVQ F1,16(R0)
    CMP $2,R2
    BEQ made
    BROADCAST(8,F4,V4)
    VADD V4.H8,V0.H8,V2.H8
    VADD V4.H8,V1.H8,V3.H8
    FSTPQ (F2,F3),32(R0)
    CMP $3,R2
    BEQ made
    BROADCAST(12,F8,V8)
    VADD V8.H8,V0.H8,V4.H8
    VADD V8.H8,V1.H8,V5.H8
    VADD V8.H8,V2.H8,V6.H8
    VADD V8.H8,V3.H8,V7.H8
    FSTPQ (F4,F5),64(R0)
    FSTPQ (F6,F7),96(R0)
made:
    RET

// R0 final output, R1 partial sums, R2 packed A, R3 table. R6 bit 0
// requests the partial read; bit 1 the final write. R8/R9 cover groups
// 4..6 and 7. R10/R11 select banks for groups 2 and 3.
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
#define STORE VSXTL V0.H4,V0.S4; FMOVQ.P F0,16(R0)
#define ADDOLD FMOVD.P 8(R1),F7; VADD V7.H4,V0.H4,V0.H4
#define FINISH(load,done,tail) \
    TBZ $0,R6,done; \
tail: \
    load; ADDOLD; STORE; SUBS $1,R4; BNE tail; RET; \
done: \
    load; STORE; SUBS $1,R4; BNE done; RET
#define PASS(load,first,later,final,done,tail) \
    TBNZ $1,R6,final; TBNZ $0,R6,later; \
first: \
    load; FMOVD.P F0,8(R1); SUBS $1,R4; BNE first; RET; \
later: \
    load; FMOVD (R1),F7; VADD V7.H4,V0.H4,V0.H4; FMOVD.P F0,8(R1); SUBS $1,R4; BNE later; RET; \
final: \
    FINISH(load,done,tail)
#define X1 FIRST; EXTRA(R7)
#define X2 PAIR; EXTRA(R7)
#define X3 TRIPLE; EXTRA(R7)
#define X6 SIX; EXTRA(R7)

TEXT ·scan(SB),NOSPLIT,$0-64
    MOVD dst+0(FP),R0
    MOVD prev+8(FP),R1
    MOVD src+16(FP),R2
    MOVD table+24(FP),R3
    MOVD m+32(FP),R4
    MOVD count+40(FP),R5
    MOVD flags+48(FP),R6
    MOVD extra+56(FP),R7
    TBNZ $3,R6,masks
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
masks:
    VMOVI $0,V0.B16
    MOVD R3,R8
    MOVD R5,R9
more:
    EXTRA(R8)
    ADD $128,R8
    SUBS $1,R9
    BNE more
    TBZ $0,R6,post
    FMOVD (R1),F7
    VADD V7.H4,V0.H4,V0.H4
post:
    TBNZ $1,R6,emit
    FMOVD.P F0,8(R1)
    SUBS $1,R4
    BNE masks
    RET
emit:
    ADD $8,R1
    STORE
    SUBS $1,R4
    BNE masks
    RET

// Expand each pair of two's-complement bits into four equal byte lanes.
// The high two bits survive a variable left shift and signed shift back.
// R5 full 16-column blocks, R6 four-column groups, R7 0..3 actual last columns.
#define BROAD(k) VLD1R.P (R1),[k.B16]
#define MUL(k,b) VSSHL V2.B16,k.B16,k.B16; VSSHR $6,k.B16,k.B16; \
    VSMLAL k.B8,b.B8,V0.H8; VSMLAL2 k.B16,b.B16,V1.H8
TEXT ·directRows(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD b+16(FP),R2
    MOVD m+24(FP),R3
    MOVD k+32(FP),R4
    VMOVI $6,V2.B16
    VMOVI $4,V3.B16
    VMOVI $2,V4.B16
    VMOVI $0,V5.B16
    VZIP1 V3.S4,V2.S4,V2.S4
    VZIP1 V5.S4,V4.S4,V4.S4
    VZIP1 V4.D2,V2.D2,V2.D2
    LSR $4,R4,R5
    LSR $2,R4,R6
    AND $3,R4,R7
    CBZ R7,directRow
    ADD R6<<4,R2,R9
    TBZ $1,R7,oneColumn
    FMOVD (R9),F16
    TBZ $0,R7,directRow
    MOVWU 8(R9),R10
    VMOV R10,V16.S[2]
    B directRow
oneColumn:
    FMOVS (R9),F16
directRow:
    MOVD R2,R8
    MOVD R5,R9
    VMOVI $0,V0.B16
    VMOVI $0,V1.B16
    CBZ R9,directPairs
directBlock:
    BROAD(V8)
    BROAD(V9)
    BROAD(V10)
    BROAD(V11)
    FLDPQ.P 32(R8),(F12,F13)
    FLDPQ.P 32(R8),(F14,F15)
    MUL(V8,V12)
    MUL(V9,V13)
    MUL(V10,V14)
    MUL(V11,V15)
    SUBS $1,R9
    BNE directBlock
directPairs:
    TBZ $1,R6,directSingle
    BROAD(V8)
    BROAD(V9)
    FLDPQ.P 32(R8),(F12,F13)
    MUL(V8,V12)
    MUL(V9,V13)
directSingle:
    TBZ $0,R6,directTail
    BROAD(V8)
    FMOVQ (R8),F12
    MUL(V8,V12)
directTail:
    CBZ R7,directEnd
    BROAD(V8)
    MUL(V8,V16)
directEnd:
    VADD V1.H8,V0.H8,V0.H8
    VEXT $8,V0.B16,V0.B16,V3.B16
    VADD V3.H4,V0.H4,V0.H4
    STORE
    SUBS $1,R3
    BNE directRow
    RET
