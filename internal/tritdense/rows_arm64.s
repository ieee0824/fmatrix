//go:build !purego

#include "textflag.h"

// Signed 16-byte dot product into four int32 lanes.
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define ZERO4(a,b,c,d) \
    VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define ENTRY \
    MOVD dst+0(FP),R0; MOVD a+8(FP),R1; MOVD b+16(FP),R2; \
    MOVD m+24(FP),R3; MOVD k+32(FP),R4
#define START \
    MOVD R1,R5; ADD R4,R1,R6; ADD R4<<1,R1,R7; ADD R4,R7,R8; \
    MOVD R2,R9; LSR $5,R4,R10; \
    ZERO4(V0,V1,V2,V3); ZERO4(V4,V5,V6,V7)
#define LOAD4 \
    FLDPQ.P 32(R5),(F16,F17); FLDPQ.P 32(R6),(F18,F19); \
    FLDPQ.P 32(R7),(F20,F21); FLDPQ.P 32(R8),(F22,F23)
#define FIRST(a,b,c,d,x) \
    DOT(a,16,x); DOT(b,18,x); DOT(c,20,x); DOT(d,22,x)
#define SECOND(a,b,c,d,x) \
    DOT(a,17,x); DOT(b,19,x); DOT(c,21,x); DOT(d,23,x)
#define FOLD4(a,b,c,d,e,f,g,h) \
    VADD e.S4,a.S4,a.S4; VADD f.S4,b.S4,b.S4; \
    VADD g.S4,c.S4,c.S4; VADD h.S4,d.S4,d.S4

// R1 still points at the first row of the group. If fewer than four
// rows remain, finish on the last four rows of A. Repeated outputs
// receive their same prefix before any scalar tail is added.
#define NEXT(shift,bytes) \
    SUBS $4,R3; BEQ end; CMP $4,R3; BLT partial; \
    ADD R4<<2,R1,R1; ADD $bytes,R0; B group; \
partial: \
    MUL R4,R3,R11; ADD R11,R1,R1; ADD R3<<shift,R0,R0; \
    MOVD $4,R3; B group; \
end: \
    RET

TEXT ·rowsDot(SB),NOSPLIT,$0-40
    ENTRY
group:
    START
depth:
    FLDPQ.P 32(R9),(F24,F25)
    LOAD4
    FIRST(0,1,2,3,24)
    SECOND(4,5,6,7,25)
    SUBS $1,R10
    BNE depth
    FOLD4(V0,V1,V2,V3,V4,V5,V6,V7)
    VADDP V1.S4,V0.S4,V8.S4
    VADDP V3.S4,V2.S4,V9.S4
    VADDP V9.S4,V8.S4,V8.S4
    FMOVQ F8,(R0)
    NEXT(2,16)

// Deinterleave both right columns inside the dot loop. Each is
// consumed by four consecutive rows without writing a staging panel.
TEXT ·rowsPair(SB),NOSPLIT,$0-40
    ENTRY
group:
    START
    ZERO4(V8,V9,V10,V11)
    ZERO4(V12,V13,V14,V15)
depth:
    VLD2.P 32(R9),[V24.B16,V25.B16]
    LOAD4
    VLD2.P 32(R9),[V26.B16,V27.B16]
    FIRST(0,2,4,6,24)
    FIRST(1,3,5,7,25)
    SECOND(8,10,12,14,26)
    SECOND(9,11,13,15,27)
    SUBS $1,R10
    BNE depth
    FOLD4(V0,V1,V2,V3,V8,V9,V10,V11)
    FOLD4(V4,V5,V6,V7,V12,V13,V14,V15)
    VADDP V1.S4,V0.S4,V8.S4
    VADDP V3.S4,V2.S4,V9.S4
    VADDP V5.S4,V4.S4,V10.S4
    VADDP V7.S4,V6.S4,V11.S4
    VADDP V9.S4,V8.S4,V8.S4
    VADDP V11.S4,V10.S4,V9.S4
    FSTPQ (F8,F9),(R0)
    NEXT(3,32)
