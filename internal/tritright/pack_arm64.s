//go:build !purego

#include "textflag.h"

#define IN MOVD dst+0(FP),R0; MOVD b+8(FP),R1; MOVD blocks+16(FP),R2
#define PAIR(x) VTBL V31.B16,[x.B16],x.B16
#define ORDER IN; MOVD order+24(FP),R3; FMOVQ (R3),F31
#define READ4(a,b,c,d) VLD4.P 32(R1),[a.B8,b.B8,c.B8,d.B8]
#define WRITE4(a,b,c,d) VST1.P [a.B8,b.B8,c.B8,d.B8],32(R0)
#define PACK4 \
    READ4(V0,V1,V2,V3); READ4(V4,V5,V6,V7); \
    READ4(V8,V9,V10,V11); READ4(V12,V13,V14,V15); \
    WRITE4(V0,V1,V2,V3); WRITE4(V4,V5,V6,V7); \
    WRITE4(V8,V9,V10,V11); WRITE4(V12,V13,V14,V15)

TEXT ·wideRight4NEON(SB),NOSPLIT,$0-24
    IN
next:
    PACK4
    PACK4
    PACK4
    PACK4
    SUBS $1,R2
    BNE next
    RET

// Each LD3 or LD4 takes eight complete rows. One TBL per pair then
// gives columns in order, ready for a single contiguous store.
#define READ6(a,b,c) VLD3.P 48(R1),[a.H8,b.H8,c.H8]
#define ZIP6(a,b,c) PAIR(a); PAIR(b); PAIR(c)
#define WRITE6(a,b,c) VST1.P [a.B16,b.B16,c.B16],48(R0)
#define PACK6 \
    READ6(V0,V1,V2); READ6(V3,V4,V5); READ6(V6,V7,V8); READ6(V9,V10,V11); \
    ZIP6(V0,V1,V2); ZIP6(V3,V4,V5); ZIP6(V6,V7,V8); ZIP6(V9,V10,V11); \
    WRITE6(V0,V1,V2); WRITE6(V3,V4,V5); WRITE6(V6,V7,V8); WRITE6(V9,V10,V11)

TEXT ·wideRight6NEON(SB),NOSPLIT,$0-32
    ORDER
next:
    PACK6
    PACK6
    SUBS $1,R2
    BNE next
    RET

#define READ8(a,b,c,d) VLD4.P 64(R1),[a.H8,b.H8,c.H8,d.H8]
#define ZIP8(a,b,c,d) PAIR(a); PAIR(b); PAIR(c); PAIR(d)
#define WRITE8(a,b,c,d) VST1.P [a.B16,b.B16,c.B16,d.B16],64(R0)
#define PACK8 \
    READ8(V0,V1,V2,V3); READ8(V4,V5,V6,V7); \
    READ8(V8,V9,V10,V11); READ8(V12,V13,V14,V15); \
    ZIP8(V0,V1,V2,V3); ZIP8(V4,V5,V6,V7); \
    ZIP8(V8,V9,V10,V11); ZIP8(V12,V13,V14,V15); \
    WRITE8(V0,V1,V2,V3); WRITE8(V4,V5,V6,V7); \
    WRITE8(V8,V9,V10,V11); WRITE8(V12,V13,V14,V15)

TEXT ·wideRight8NEON(SB),NOSPLIT,$0-32
    ORDER
next:
    PACK8
    PACK8
    SUBS $1,R2
    BNE next
    RET
