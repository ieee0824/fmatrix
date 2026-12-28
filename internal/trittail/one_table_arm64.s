//go:build !purego && !armprobe

#include "textflag.h"

// The first eight signed halfwords form V0. R9 is the ninth. Add one
// high-trit correction to all nine results at once.
#define PLUS9(z) \
    VMOV z,V1.H[0]; VDUP V1.H[0],V1.H8; ADD z,R9,R8; \
    VADD V1.H8,V0.H8,V2.H8; FMOVQ.P F2,16(R0); MOVH.P R8,2(R0)
#define PLUS27(z) \
    ADD R5,z,R12; SUB R5,z,R13; PLUS9(z); PLUS9(R12); PLUS9(R13)
TEXT ·oneTernary(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    MOVB (R1),R3
    NEG R3,R5
    CMP $1,R2
    BEQ oneDigit
    MOVB 1(R1),R4
    VMOVI $0,V0.B16
    VMOV R3,V0.H[1]
    VMOV R5,V0.H[2]
    VMOV R4,V0.H[3]
    ADD R3,R4,R6
    SUB R3,R4,R7
    VMOV R6,V0.H[4]
    VMOV R7,V0.H[5]
    NEG R4,R10
    NEG R7,R11
    NEG R6,R9
    VMOV R10,V0.H[6]
    VMOV R11,V0.H[7]
    FMOVQ.P F0,16(R0)
    MOVH.P R9,2(R0)
    CMP $2,R2
    BEQ oneReady
    MOVB 2(R1),R5
    NEG R5,R6
    PLUS9(R5)
    PLUS9(R6)
    CMP $3,R2
    BEQ oneReady
    MOVB 3(R1),R6
    NEG R6,R7
    PLUS27(R6)
    PLUS27(R7)
    CMP $4,R2
    BEQ oneReady
    MOVB 4(R1),R7
    ADD R6,R7,R10
    SUB R6,R7,R11
    PLUS27(R7)
    PLUS27(R10)
    PLUS27(R11)
    NEG R7,R7
    ADD R6,R7,R10
    SUB R6,R7,R11
    PLUS27(R7)
    PLUS27(R10)
    PLUS27(R11)
oneReady:
    RET
oneDigit:
    MOVH ZR,(R0)
    MOVH R3,2(R0)
    MOVH R5,4(R0)
    RET

// The first item is the preceding group's last value. This function
// is used only for a shared final binary subset, never an empty table.
TEXT ·oneExtra(SB),NOSPLIT,$0-24
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD width+16(FP),R2
    MOVH (R0),R3
    MOVB (R1),R4
    ADD R3,R4
    MOVH R4,2(R0)
    CMP $1,R2
    BEQ done
    MOVB 1(R1),R5
    ADD R5,R3,R6
    ADD R5,R4,R7
    MOVH R6,4(R0)
    MOVH R7,6(R0)
    CMP $2,R2
    BEQ done
    MOVB 2(R1),R5
    ADD R5,R3,R8
    ADD R5,R4,R9
    ADD R5,R6,R10
    ADD R5,R7,R11
    MOVH R8,8(R0)
    MOVH R9,10(R0)
    MOVH R10,12(R0)
    MOVH R11,14(R0)
    CMP $3,R2
    BEQ done
    MOVB 3(R1),R5
    VMOV R5,V1.H[0]
    VDUP V1.H[0],V1.H8
    FMOVQ (R0),F0
    VADD V1.H8,V0.H8,V0.H8
    FMOVQ F0,16(R0)
done:
    RET

// Use the original byte selectors. Separate loops avoid reading an
// uninitialized destination on the first pass.
#define T1 MOVBU.P 1(R1),R12; MOVH (R2)(R12<<1),R12
#define T2 \
    MOVBU 1(R1),R13; MOVBU.P 2(R1),R12; MOVH (R9)(R13<<1),R13; \
    MOVH (R2)(R12<<1),R12; ADD R13,R12
#define T3 \
    MOVBU 1(R1),R13; MOVBU 2(R1),R14; MOVBU.P 3(R1),R12; \
    MOVH (R9)(R13<<1),R13; MOVH (R10)(R14<<1),R14; MOVH (R2)(R12<<1),R12; \
    ADD R14,R13; ADD R13,R12
#define T4 T3; MOVBU.P 1(R1),R13; MOVH (R7)(R13<<1),R13; ADD R13,R12
#define T5 \
    T3; MOVBU 1(R1),R13; MOVBU.P 2(R1),R14; \
    MOVH (R7)(R13<<1),R13; MOVH (R7)(R14<<1),R14; ADD R14,R13; ADD R13,R12
#define T6 \
    MOVBU 1(R1),R13; MOVBU 2(R1),R14; MOVBU 3(R1),R15; \
    MOVBU 4(R1),R19; MOVBU 5(R1),R20; MOVBU.P 6(R1),R12; \
    MOVH (R2)(R13<<1),R13; MOVH (R2)(R14<<1),R14; MOVH (R7)(R15<<1),R15; \
    MOVH (R7)(R19<<1),R19; MOVH (R7)(R20<<1),R20; MOVH (R2)(R12<<1),R12; \
    ADD R14,R13; ADD R19,R15; ADD R20,R12; ADD R15,R13; ADD R13,R12
#define T7 T6; MOVBU.P 1(R1),R13; MOVH (R8)(R13<<1),R13; ADD R13,R12
#define ADDMASK \
    MOVBU.P 1(R1),R13; LSR $4,R13,R14; AND $15,R13,R13; \
    MOVH (R6)(R13<<1),R13; MOVH (R6)(R14<<1),R14; SUB R14,R13; ADD R13,R12
#define X1 T1; ADDMASK
#define X2 T2; ADDMASK
#define X3 T3; ADDMASK
#define X6 T6; ADDMASK
#define EMIT MOVW.P R12,4(R0); SUBS $1,R3
#define SCAN(load,first,more) \
    TBNZ $0,R5,more; \
first: \
    load; EMIT; BNE first; RET; \
more: \
    MOVW (R0),R11; load; ADD R11,R12; EMIT; BNE more; RET

TEXT ·scanOne(SB),NOSPLIT,$0-56
    MOVD dst+0(FP),R0
    MOVD src+8(FP),R1
    MOVD table+16(FP),R2
    MOVD m+24(FP),R3
    MOVD count+32(FP),R4
    MOVD flags+40(FP),R5
    MOVD extra+48(FP),R6
    ADD $482,R2,R7
    ADD $964,R2,R8
    MOVD R2,R9
    MOVD R2,R10
    TBZ $1,R5,choose
    ADD $486,R2,R9
    ADD $972,R2,R10
choose:
    CBNZ R6,mixed
    CMP $3,R4
    BEQ three
    CMP $6,R4
    BEQ six
    CMP $1,R4
    BEQ single
    CMP $2,R4
    BEQ two
    CMP $4,R4
    BEQ four
    CMP $5,R4
    BEQ five
    SCAN(T7,f7,m7)
single:
    SCAN(T1,f1,m1)
two:
    SCAN(T2,f2,m2)
three:
    SCAN(T3,f3,m3)
four:
    SCAN(T4,f4,m4)
five:
    SCAN(T5,f5,m5)
six:
    SCAN(T6,f6,m6)
mixed:
    ADD R6<<1,R2,R6
    CMP $3,R4
    BEQ x3
    CMP $6,R4
    BEQ x6
    CMP $1,R4
    BEQ x1
    SCAN(X2,xf2,xm2)
x1:
    SCAN(X1,xf1,xm1)
x3:
    SCAN(X3,xf3,xm3)
x6:
    SCAN(X6,xf6,xm6)
