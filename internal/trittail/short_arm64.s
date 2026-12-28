//go:build !purego && !armprobe

#include "textflag.h"

// Each row has exactly one selector. Decode 16 rows at once, including
// -128 on the right. A final overlapping packet writes the same values
// as the preceding packet, never reading a byte outside the matrix.
#define READ1(a,b,c,d) VLD1R.P 1(R2),[a.B16]
#define READ2(a,b,c,d) VLD2R.P 2(R2),[a.B16,b.B16]
#define READ4(a,b,c,d) VLD4R.P 4(R2),[a.B16,b.B16,c.B16,d.B16]
#define MUL1(lo,hi,x,a,b,c,d) lo x.B8,a.B8,V20.H8; hi x.B16,a.B16,V24.H8
#define MUL2(lo,hi,x,a,b,c,d) \
    MUL1(lo,hi,x,a,b,c,d); lo x.B8,b.B8,V21.H8; hi x.B16,b.B16,V25.H8
#define MUL4(lo,hi,x,a,b,c,d) \
    MUL2(lo,hi,x,a,b,c,d); lo x.B8,c.B8,V22.H8; hi x.B16,c.B16,V26.H8; \
    lo x.B8,d.B8,V23.H8; hi x.B16,d.B16,V27.H8
#define OUT1 \
    VSXTL V20.H4,V28.S4; VSXTL2 V20.H8,V29.S4; \
    VSXTL V24.H4,V30.S4; VSXTL2 V24.H8,V31.S4; \
    VST1.P [V28.S4,V29.S4,V30.S4,V31.S4],64(R0)
#define TWO(a,b) \
    VSXTL a.H4,V28.S4; VSXTL b.H4,V29.S4; \
    VSXTL2 a.H8,V30.S4; VSXTL2 b.H8,V31.S4; \
    VST2.P [V28.S4,V29.S4],32(R0); VST2.P [V30.S4,V31.S4],32(R0)
#define OUT2 TWO(V20,V21); TWO(V24,V25)
#define FOUR(a,b,c,d) \
    VSXTL a.H4,V28.S4; VSXTL b.H4,V29.S4; VSXTL c.H4,V30.S4; VSXTL d.H4,V31.S4; \
    VST4.P [V28.S4,V29.S4,V30.S4,V31.S4],64(R0); \
    VSXTL2 a.H8,V28.S4; VSXTL2 b.H8,V29.S4; VSXTL2 c.H8,V30.S4; VSXTL2 d.H8,V31.S4; \
    VST4.P [V28.S4,V29.S4,V30.S4,V31.S4],64(R0)
#define OUT4 FOUR(V20,V21,V22,V23); FOUR(V24,V25,V26,V27)
#define MORE(label,shift) \
    SUBS $16,R3; BGE label; CMN $16,R3; BEQ done; \
    ADD R3,R1; ADD R3<<shift,R0; MOVD $0,R3; B label
#define LANE(amt,x) VSHL amt,V0.B16,x.B16; VSSHR $6,x.B16,x.B16
#define WIDTH(read,mul,store,shift) \
    MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD b+16(FP),R2; \
    MOVD m+24(FP),R3; MOVD k+32(FP),R4; MOVD lut+40(FP),R5; \
    SUB $16,R3; read(V8,V9,V10,V11); CMP $1,R4; BNE multi; VMOVI $1,V1.B16; \
first: \
    FMOVQ.P 16(R1),F0; VCMHI V1.B16,V0.B16,V3.B16; VORR V0.B16,V3.B16,V3.B16; \
    mul(VSMULL,VSMULL2,V3,V8,V9,V10,V11); store; MORE(first,shift); \
multi: \
    read(V12,V13,V14,V15); CMP $3,R4; BNE mapcheck; read(V16,V17,V18,V19); \
mapcheck: \
    CBZ R5,block; VLD1 (R5),[V1.B16,V2.B16]; \
block: \
    FMOVQ.P 16(R1),F0; CBZ R5,raw; VTBL V0.B16,[V1.B16,V2.B16],V0.B16; \
raw: \
    LANE($6,V3); LANE($4,V4); mul(VSMULL,VSMULL2,V3,V8,V9,V10,V11); \
    mul(VSMLAL,VSMLAL2,V4,V12,V13,V14,V15); CMP $3,R4; BNE emit; \
    LANE($2,V5); mul(VSMLAL,VSMLAL2,V5,V16,V17,V18,V19); \
emit: \
    store; MORE(block,shift); \
done: \
    RET

TEXT ·shortOne(SB),NOSPLIT,$0-48
    WIDTH(READ1,MUL1,OUT1,2)

TEXT ·shortTwo(SB),NOSPLIT,$0-48
    WIDTH(READ2,MUL2,OUT2,3)

TEXT ·shortFour(SB),NOSPLIT,$0-48
    WIDTH(READ4,MUL4,OUT4,4)
