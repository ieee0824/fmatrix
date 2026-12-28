//go:build !purego && !armprobe

#include "textflag.h"

// Each right group has four pairs of bytes. Deinterleave by column and
// by digit position, once for the entire set of rows.
#define RIGHT(r,a,b,c,d,e,f,g,h) \
    VLD4.P 64(r),[V4.B16,V5.B16,V6.B16,V7.B16]; \
    VLD4 (r),[V8.B16,V9.B16,V10.B16,V11.B16]; \
    VUZP1 V8.B16,V4.B16,a.B16; VUZP2 V8.B16,V4.B16,e.B16; \
    VUZP1 V9.B16,V5.B16,b.B16; VUZP2 V9.B16,V5.B16,f.B16; \
    VUZP1 V10.B16,V6.B16,c.B16; VUZP2 V10.B16,V6.B16,g.B16; \
    VUZP1 V11.B16,V7.B16,d.B16; VUZP2 V11.B16,V7.B16,h.B16
#define SIGN(v,n) VSHL n,v.B16,V12.B16; VSSHR $6,V12.B16,V12.B16
#define DOT(a,b,i) WORD $(0x4e809400+((i)<<16)+(12<<5)); WORD $(0x4e809401+(((i)+1)<<16)+(12<<5))
#define WIDE(a,b,i) \
    VSMLAL V12.B8,a.B8,V0.H8; VSMLAL2 V12.B16,a.B16,V1.H8; \
    VSMLAL V12.B8,b.B8,V2.H8; VSMLAL2 V12.B16,b.B16,V3.H8
#define DOTINIT VMOVI $0,V0.B16; VMOVI $0,V1.B16
#define WIDEINIT DOTINIT; VMOVI $0,V2.B16; VMOVI $0,V3.B16
#define DOTEND VADDP V1.S4,V0.S4,V0.S4; VADDP V0.S4,V0.S4,V0.S4; FMOVD.P F0,8(R0)
#define WIDEEND \
    VADD V1.H8,V0.H8,V0.H8; VADD V3.H8,V2.H8,V2.H8; \
    VADDP V2.H8,V0.H8,V0.H8; VADDP V0.H8,V0.H8,V0.H8; VADDP V0.H8,V0.H8,V0.H8; \
    VSXTL V0.H4,V0.S4; FMOVD.P F0,8(R0)
#define TAIL(op) \
    SIGN(V4,$6); op(V16,V17,16); SIGN(V4,$4); op(V18,V19,18); \
    SIGN(V4,$2); op(V20,V21,20); VSSHR $6,V4.B16,V12.B16; op(V22,V23,22)
#define HEAD(op) \
    SIGN(V5,$6); op(V24,V25,24); SIGN(V5,$4); op(V26,V27,26); \
    SIGN(V5,$2); op(V28,V29,28); VSSHR $6,V5.B16,V12.B16; op(V30,V31,30)
#define READ8 FMOVD (R1),F4; MOVD (R1)(R6),R7; VMOV R7,V4.D[1]; ADD R5,R1
#define READ4 FMOVS (R1),F4; MOVWU (R1)(R6),R7; VMOV R7,V4.S[1]; ADD R5,R1
#define READ2 MOVHU (R1),R7; MOVHU (R1)(R6),R8; ORR R8<<16,R7; VMOV R7,V4.S[0]; ADD R5,R1
#define READ1 MOVBU.P 1(R1),R7; VMOV R7,V4.S[0]
#define READH MOVHU.P 2(R1),R7; VMOV R7,V4.S[0]
#define ROW(label,load,init,op,end) \
label: \
    load; init; TAIL(op); end; SUBS $1,R4; BNE label; RET
#define ALL(init,op,end) \
    MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD b+16(FP),R2; \
    MOVD tail+24(FP),R3; MOVD m+32(FP),R4; MOVD groups+40(FP),R5; \
    RIGHT(R3,V16,V17,V18,V19,V20,V21,V22,V23); \
    CMP $16,R5; BLE oneBlock; RIGHT(R2,V24,V25,V26,V27,V28,V29,V30,V31); \
twoBlocks: \
    FMOVQ (R1),F5; ADD R5,R1; FMOVQ -16(R1),F4; init; \
    HEAD(op); TAIL(op); end; SUBS $1,R4; BNE twoBlocks; RET; \
oneBlock: \
    SUB $8,R5,R6; CMP $8,R5; BGT x8; SUB $4,R5,R6; CMP $4,R5; BGT x4; \
    SUB $2,R5,R6; CMP $2,R5; BGT x2; BEQ xh; \
    ROW(x1,READ1,init,op,end); ROW(xh,READH,init,op,end); ROW(x2,READ2,init,op,end); \
    ROW(x4,READ4,init,op,end); ROW(x8,READ8,init,op,end)

TEXT ·twoDot(SB),NOSPLIT,$0-48
    ALL(DOTINIT,DOT,DOTEND)

TEXT ·twoWide(SB),NOSPLIT,$0-48
    ALL(WIDEINIT,WIDE,WIDEEND)
