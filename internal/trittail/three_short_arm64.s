//go:build !purego && !armprobe

#include "textflag.h"

// For 8..15 rows use the low eight lanes; otherwise use all sixteen.
// Any overlap at the end writes identical complete products, never adds.
#define READ(a,b,c) VLD3R.P 3(R2),[a.B16,b.B16,c.B16]
#define LOW(op,x,a,b,c) op x.B8,a.B8,V20.H8; op x.B8,b.B8,V21.H8; op x.B8,c.B8,V22.H8
#define HI(op,x,a,b,c) op x.B16,a.B16,V24.H8; op x.B16,b.B16,V25.H8; op x.B16,c.B16,V26.H8
#define HALF(op,op2,x,a,b,c) LOW(op,x,a,b,c)
#define FULL(op,op2,x,a,b,c) LOW(op,x,a,b,c); HI(op2,x,a,b,c)
#define OUT(a,b,c) \
    VSXTL a.H4,V28.S4; VSXTL b.H4,V29.S4; VSXTL c.H4,V30.S4; \
    VST3.P [V28.S4,V29.S4,V30.S4],48(R0); \
    VSXTL2 a.H8,V28.S4; VSXTL2 b.H8,V29.S4; VSXTL2 c.H8,V30.S4; \
    VST3.P [V28.S4,V29.S4,V30.S4],48(R0)
#define STORE8 OUT(V20,V21,V22)
#define STORE16 STORE8; OUT(V24,V25,V26)
#define MORE(label,step) \
    SUBS step,R3; BGE label; CMN step,R3; BEQ done; \
    ADD R3,R1; ADD R3<<3,R0; ADD R3<<2,R0; MOVD $0,R3; B label
#define LANE(amt,x) VSHL amt,V0.B16,x.B16; VSSHR $6,x.B16,x.B16
#define LOAD8 FMOVD.P 8(R1),F0
#define LOAD16 FMOVQ.P 16(R1),F0
#define PACKET(load,mul,store,step,first,multi,mapcheck,block,raw,emit) \
    SUB step,R3; CMP $1,R4; BNE multi; VMOVI $1,V1.B16; \
first: \
    load; VCMHI V1.B16,V0.B16,V3.B16; VORR V0.B16,V3.B16,V3.B16; \
    mul(VSMULL,VSMULL2,V3,V8,V9,V10); store; MORE(first,step); \
multi: \
    READ(V12,V13,V14); CMP $3,R4; BNE mapcheck; READ(V16,V17,V18); \
mapcheck: \
    CBZ R5,block; VLD1 (R5),[V1.B16,V2.B16]; \
block: \
    load; CBZ R5,raw; VTBL V0.B16,[V1.B16,V2.B16],V0.B16; \
raw: \
    LANE($6,V3); LANE($4,V4); mul(VSMULL,VSMULL2,V3,V8,V9,V10); \
    mul(VSMLAL,VSMLAL2,V4,V12,V13,V14); CMP $3,R4; BNE emit; \
    LANE($2,V5); mul(VSMLAL,VSMLAL2,V5,V16,V17,V18); \
emit: \
    store; MORE(block,step)

TEXT ·shortThree(SB),NOSPLIT,$0-48
    MOVD dst+0(FP),R0
    MOVD data+8(FP),R1
    MOVD b+16(FP),R2
    MOVD m+24(FP),R3
    MOVD k+32(FP),R4
    MOVD lut+40(FP),R5
    READ(V8,V9,V10)
    CMP $16,R3
    BLT half
    PACKET(LOAD16,FULL,STORE16,$16,first,multi,mapcheck,block,raw,emit)
half:
    PACKET(LOAD8,HALF,STORE8,$8,first8,multi8,mapcheck8,block8,raw8,emit8)
done:
    RET

// Four to eight two-bit columns. Each packed byte becomes four groups
// of eight independent signed multipliers. The complete right operand
// remains in V0..V23. Width four has only one left byte per row.
#define FIELD(x,s) VSHL s,x.B16,V29.B16; VSSHR $6,V29.B16,V29.B16
#define TIMES(op,a,b,c) \
    op V29.B8,a.B8,V24.H8; op V29.B8,b.B8,V25.H8; op V29.B8,c.B8,V26.H8
#define BEGIN4 \
    FIELD(V27,$6); TIMES(VSMULL,V0,V1,V2); FIELD(V27,$4); TIMES(VSMLAL,V3,V4,V5); \
    FIELD(V27,$2); TIMES(VSMLAL,V6,V7,V8); VSSHR $6,V27.B16,V29.B16; TIMES(VSMLAL,V9,V10,V11)
#define EMIT8 \
    VSXTL V24.H4,V29.S4; VSXTL V25.H4,V30.S4; VSXTL V26.H4,V31.S4; \
    VST3.P [V29.S4,V30.S4,V31.S4],48(R0); \
    VSXTL2 V24.H8,V29.S4; VSXTL2 V25.H8,V30.S4; VSXTL2 V26.H8,V31.S4; \
    VST3.P [V29.S4,V30.S4,V31.S4],48(R0)

TEXT ·smallThree(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD data+8(FP),R1
    MOVD b+16(FP),R2
    MOVD m+24(FP),R3
    MOVD k+32(FP),R4
    SUB $8,R3
    READ(V0,V1,V2)
    READ(V3,V4,V5)
    READ(V6,V7,V8)
    READ(V9,V10,V11)
    CMP $4,R4
    BNE more
four:
    FMOVD.P 8(R1),F27
    BEGIN4
    EMIT8
    MORE(four,$8)
more:
    READ(V12,V13,V14)
    CMP $5,R4
    BEQ pair
    READ(V15,V16,V17)
    CMP $6,R4
    BEQ pair
    READ(V18,V19,V20)
    CMP $7,R4
    BEQ pair
    READ(V21,V22,V23)
pair:
    VLD2.P 16(R1),[V27.B8,V28.B8]
    BEGIN4
    FIELD(V28,$6)
    TIMES(VSMLAL,V12,V13,V14)
    CMP $5,R4
    BEQ emit
    FIELD(V28,$4)
    TIMES(VSMLAL,V15,V16,V17)
    CMP $6,R4
    BEQ emit
    FIELD(V28,$2)
    TIMES(VSMLAL,V18,V19,V20)
    CMP $7,R4
    BEQ emit
    VSSHR $6,V28.B16,V29.B16
    TIMES(VSMLAL,V21,V22,V23)
emit:
    EMIT8
    SUBS $8,R3
    BGE pair
    CMN $8,R3
    BEQ done
    ADD R3<<1,R1
    ADD R3<<3,R0
    ADD R3<<2,R0
    MOVD $0,R3
    B pair
done:
    RET
