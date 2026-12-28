//go:build !purego

#include "textflag.h"

// VABS of -128 has the unsigned value 128. Use unsigned maxima all the
// way through reduction. Check every original byte before overwriting it.
#define CHECK(a,b,c,d) \
    VABS a.B16,V29.B16; VABS b.B16,V30.B16; VABS c.B16,V31.B16; \
    VUMAX V29.B16,V25.B16,V25.B16; VABS d.B16,V29.B16; \
    VUMAX V30.B16,V26.B16,V26.B16; VUMAX V31.B16,V27.B16,V27.B16; \
    VUMAX V29.B16,V28.B16,V28.B16
#define STEP(k,a,b,c,d) \
    CHECK(a,b,c,d); \
    VMLA k.B16,a.B16,V16.B16; VMLA k.B16,c.B16,V18.B16; \
    VMLA k.B16,b.B16,V17.B16; VMLA k.B16,d.B16,V19.B16
#define EXTEND(x,lo,hi) VSSHLL $3,x.B8,lo.H8; VSSHLL2 $3,x.B16,hi.H8
// SQRDMULH Vi.8H, Vi.8H, V24.8H. For all -121 <= X <= 121,
// round(-4315*(8*X)/32768) equals -nearest(256*X/243).
#define ROUND(i) WORD $(0x6e78b400+((i)<<5)+(i))

TEXT ·packNEON(SB),NOSPLIT,$0-33
    MOVD dst+0(FP),R0
    MOVD a+8(FP),R1
    MOVD groups+16(FP),R2
    MOVD k+24(FP),R3
    VMOVI $81,V20.B16
    VMOVI $27,V21.B16
    VMOVI $9,V22.B16
    VMOVI $3,V23.B16
    MOVD $-4315,R4
    VDUP R4,V24.H8
    VMOVI $0,V25.B16
    VMOVI $0,V26.B16
    VMOVI $0,V27.B16
    VMOVI $0,V28.B16
strip:
    LSR $5,R3,R4
    ADD R3,R1,R5
    ADD R3<<1,R1,R6
    ADD R3<<2,R1,R8
    ADD R3<<3,R1,R12
    ADD R3,R6,R7
    ADD R3,R8,R9
    ADD R3<<1,R8,R10
    ADD R3,R12,R13
    ADD R3,R10,R11
depth:
    // Two sets of five rows, consuming 32 columns at a time.
    FLDPQ.P 32(R12),(F16,F17)
    FLDPQ.P 32(R13),(F18,F19)
    FLDPQ.P 32(R1),(F0,F1)
    FLDPQ.P 32(R5),(F2,F3)
    FLDPQ.P 32(R6),(F4,F5)
    FLDPQ.P 32(R7),(F6,F7)
    CHECK(V16,V17,V18,V19)
    FLDPQ.P 32(R8),(F8,F9)
    FLDPQ.P 32(R9),(F10,F11)
    STEP(V20,V0,V1,V2,V3)
    FLDPQ.P 32(R10),(F12,F13)
    FLDPQ.P 32(R11),(F14,F15)
    STEP(V21,V4,V5,V6,V7)
    STEP(V22,V8,V9,V10,V11)
    STEP(V23,V12,V13,V14,V15)
    EXTEND(V16,V0,V1)
    EXTEND(V18,V2,V3)
    EXTEND(V17,V4,V5)
    EXTEND(V19,V6,V7)
    ROUND(0)
    ROUND(1)
    ROUND(2)
    ROUND(3)
    ROUND(4)
    ROUND(5)
    ROUND(6)
    ROUND(7)
    VUZP1 V1.B16,V0.B16,V8.B16
    VUZP1 V3.B16,V2.B16,V9.B16
    VUZP1 V5.B16,V4.B16,V10.B16
    VUZP1 V7.B16,V6.B16,V11.B16
    VST2.P [V8.D2,V9.D2],32(R0)
    VST2.P [V10.D2,V11.D2],32(R0)
    SUBS $1,R4
    BNE depth
    MOVD R13,R1
    SUBS $1,R2
    BNE strip
    VUMAX V26.B16,V25.B16,V25.B16
    VUMAX V28.B16,V27.B16,V27.B16
    VUMAX V27.B16,V25.B16,V25.B16
    VUMAXV V25.B16,V25
    VMOV V25.B[0],R4
    CMP $1,R4
    CSET LS,R4
    MOVB R4,ret+32(FP)
    RET
