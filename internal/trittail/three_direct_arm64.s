//go:build !purego && !armprobe

#include "textflag.h"

// Each four rows of B use a single byte in the packed row of A. Turn
// 4x16 values of one column into one vector for each two-bit position.
// The same 12 or 24 vectors stay resident across all rows.
#define TRANSPOSE(a,b,c,d) \
    VUZP1 b.B16,a.B16,V0.B16; VUZP2 b.B16,a.B16,V1.B16; \
    VUZP1 d.B16,c.B16,V2.B16; VUZP2 d.B16,c.B16,V3.B16; \
    VUZP1 V2.B16,V0.B16,a.B16; VUZP1 V3.B16,V1.B16,b.B16; \
    VUZP2 V2.B16,V0.B16,c.B16; VUZP2 V3.B16,V1.B16,d.B16
#define LAST \
    VLD3.P 48(R3),[V8.B16,V9.B16,V10.B16]; VLD3.P 48(R3),[V11.B16,V12.B16,V13.B16]; \
    VLD3.P 48(R3),[V14.B16,V15.B16,V16.B16]; VLD3.P 48(R3),[V17.B16,V18.B16,V19.B16]; \
    TRANSPOSE(V8,V11,V14,V17); TRANSPOSE(V9,V12,V15,V18); TRANSPOSE(V10,V13,V16,V19)
#define HEAD \
    VLD3.P 48(R2),[V20.B16,V21.B16,V22.B16]; VLD3.P 48(R2),[V23.B16,V24.B16,V25.B16]; \
    VLD3.P 48(R2),[V26.B16,V27.B16,V28.B16]; VLD3.P 48(R2),[V29.B16,V30.B16,V31.B16]; \
    TRANSPOSE(V20,V23,V26,V29); TRANSPOSE(V21,V24,V27,V30); TRANSPOSE(V22,V25,V28,V31)
#define IN \
    MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD b+16(FP),R2; \
    MOVD tail+24(FP),R3; MOVD m+32(FP),R4; MOVD groups+40(FP),R5; LAST
#define F0DIG(x,d) VSHL $6,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define F1DIG(x,d) VSHL $4,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define F2DIG(x,d) VSHL $2,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define F3DIG(x,d) VSSHR $6,x.B16,d.B16
#define ZERO2 VMOVI $0,V0.B16; VMOVI $0,V1.B16
#define ZERO3 ZERO2; VMOVI $0,V2.B16
#define ZERO4 ZERO3; VMOVI $0,V3.B16
#define READ8 FMOVD (R1),F4; MOVD (R1)(R6),R7; VMOV R7,V4.D[1]; ADD R5,R1
#define READ4 FMOVS (R1),F4; MOVWU (R1)(R6),R7; VMOV R7,V4.S[1]; ADD R5,R1
#define READ2 MOVHU (R1),R7; MOVHU (R1)(R6),R8; ORR R8<<16,R7; VMOV R7,V4.S[0]; ADD R5,R1
#define READ1 MOVBU.P 1(R1),R7; VMOV R7,V4.S[0]
#define READH MOVHU.P 2(R1),R7; VMOV R7,V4.S[0]
#define DOT(d,m) WORD $(0x4e809460+((m)<<16)+(d))
#define DOT3(i,x,y,z) DOT(0,i); DOT(1,i+1); DOT(2,i+2)
#define MAC(d,x) VSMLAL x.B8,V3.B8,d.H8; VSMLAL2 x.B16,V3.B16,d.H8
#define MAC3(i,x,y,z) MAC(V0,x); MAC(V1,y); MAC(V2,z)
#define EMIT FMOVD.P F3,8(R0); VST1.P V3.S[2],4(R0)
#define DOTEND \
    VADDP V1.S4,V0.S4,V3.S4; VADDP V2.S4,V2.S4,V4.S4; VADDP V4.S4,V3.S4,V3.S4; EMIT
#define MACEND \
    VADDP V1.H8,V0.H8,V3.H8; VADDP V2.H8,V2.H8,V4.H8; VADDP V4.H8,V3.H8,V3.H8; \
    VADDP V3.H8,V3.H8,V3.H8; VSXTL V3.H4,V3.S4; EMIT
#define TAIL(op) \
    F0DIG(V4,V3); op(8,V8,V9,V10); F1DIG(V4,V3); op(11,V11,V12,V13); \
    F2DIG(V4,V3); op(14,V14,V15,V16); F3DIG(V4,V3); op(17,V17,V18,V19)
#define BEGIN(op) \
    F0DIG(V5,V3); op(20,V20,V21,V22); F1DIG(V5,V3); op(23,V23,V24,V25); \
    F2DIG(V5,V3); op(26,V26,V27,V28); F3DIG(V5,V3); op(29,V29,V30,V31)
#define ROW(label,read,op,end) \
label: \
    read; ZERO3; TAIL(op); end; SUBS $1,R4; BNE label; RET
#define EACH(op,end) \
    IN; CMP $16,R5; BLE oneBlock; HEAD; \
twoBlocks: \
    FMOVQ (R1),F5; ADD R5,R1; FMOVQ -16(R1),F4; ZERO3; \
    BEGIN(op); TAIL(op); end; SUBS $1,R4; BNE twoBlocks; RET; \
oneBlock: \
    SUB $8,R5,R6; CMP $8,R5; BGT x8; SUB $4,R5,R6; CMP $4,R5; BGT x4; \
    SUB $2,R5,R6; CMP $2,R5; BGT x2; BEQ xh; \
    ROW(x1,READ1,op,end); ROW(xh,READH,op,end); ROW(x2,READ2,op,end); \
    ROW(x4,READ4,op,end); ROW(x8,READ8,op,end)

TEXT ·threeDot(SB),NOSPLIT,$0-48
    EACH(DOT3,DOTEND)

TEXT ·threeWide(SB),NOSPLIT,$0-48
    EACH(MAC3,MACEND)

// I8MM consumes two rows at a time. Columns 0 and 1 fill one complete
// 2x2 tile. For column 2 keep one output from each half and swap the
// destination columns of the second partial product before summing.
#define PACK(a,b) VZIP1 b.D2,a.D2,V0.D2; VZIP2 b.D2,a.D2,b.D2; VMOV V0.B16,a.B16
#define LASTPAIR PACK(V8,V9); PACK(V11,V12); PACK(V14,V15); PACK(V17,V18)
#define HEADPAIR PACK(V20,V21); PACK(V23,V24); PACK(V26,V27); PACK(V29,V30)
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define BOTH(f,x,y,z) f(V6,V4); f(V7,V5); MM(0,4,x); MM(1,4,z); MM(2,5,y); MM(3,5,z)
#define ZIP VZIP1 V5.D2,V4.D2,V6.D2; VZIP2 V5.D2,V4.D2,V7.D2
#define LAST16 \
    ZIP; BOTH(F0DIG,8,9,10); BOTH(F1DIG,11,12,13); BOTH(F2DIG,14,15,16); BOTH(F3DIG,17,18,19)
#define HEAD16 \
    ZIP; BOTH(F0DIG,20,21,22); BOTH(F1DIG,23,24,25); BOTH(F2DIG,26,27,28); BOTH(F3DIG,29,30,31)
#define REDUCE VREV64 V3.S4,V3.S4; VADD V2.S4,V0.S4,V0.S4; VADD V3.S4,V1.S4,V1.S4
#define WRITE \
    VST1.P V0.D[0],8(R0); VST1.P V1.S[0],4(R0); \
    VST1.P V0.D[1],8(R0); VST1.P V1.S[2],4(R0)
#define MORE(label) \
    SUBS $2,R4; BGE label; CMN $2,R4; BEQ done; SUB R5,R1; SUB $12,R0; MOVD $0,R4; B label
#define LOW(f,x,z) f(V6,V4); MM(0,4,x); MM(1,4,z)
#define LAST8 LOW(F0DIG,8,10); LOW(F1DIG,11,13); LOW(F2DIG,14,16); LOW(F3DIG,17,19)
#define HALF4(d) \
    MOVWU (R1),R7; MOVWU (R1)(R6),R8; ORR R8<<32,R7; VMOV R7,d; ADD R5,R1
#define HALF2(d) \
    MOVHU (R1),R7; MOVHU (R1)(R6),R8; ORR R8<<16,R7; VMOV R7,d; ADD R5,R1
#define HALF1(d) MOVBU.P 1(R1),R7; VMOV R7,d
#define HALFH(d) MOVHU.P 2(R1),R7; VMOV R7,d
#define PAIR(label,load) \
label: \
    load(V6.D[0]); load(V6.D[1]); ZERO2; LAST8; WRITE; MORE(label)

TEXT ·threeMM(SB),NOSPLIT,$0-48
    IN
    SUB $2,R4
    CMP $8,R5
    BLE few
    LASTPAIR
    CMP $16,R5
    BLO partial
    BEQ complete
    HEAD
    HEADPAIR
both:
    FMOVQ (R1),F4
    ADD R5,R1,R9
    FMOVQ (R9),F5
    ADD R5,R9,R1
    ZERO4
    HEAD16
    FMOVQ -16(R9),F4
    FMOVQ -16(R1),F5
    LAST16
    REDUCE
    WRITE
    MORE(both)
complete:
    FLDPQ.P 32(R1),(F4,F5)
    ZERO4
    LAST16
    REDUCE
    WRITE
    MORE(complete)
partial:
    SUB $8,R5,R6
medium:
    READ8
    FMOVD (R1),F5
    MOVD (R1)(R6),R7
    VMOV R7,V5.D[1]
    ADD R5,R1
    ZERO4
    LAST16
    REDUCE
    WRITE
    MORE(medium)
few:
    VZIP1 V9.D2,V8.D2,V8.D2
    VZIP1 V12.D2,V11.D2,V11.D2
    VZIP1 V15.D2,V14.D2,V14.D2
    VZIP1 V18.D2,V17.D2,V17.D2
    CMP $8,R5
    BEQ complete8
    SUB $4,R5,R6
    CMP $4,R5
    BGT x4
    BEQ complete4
    SUB $2,R5,R6
    CMP $2,R5
    BGT x2
    BEQ xh
    PAIR(x1,HALF1)
    PAIR(xh,HALFH)
    PAIR(x2,HALF2)
    PAIR(x4,HALF4)
complete8:
    FMOVQ.P 16(R1),F6
    ZERO2
    LAST8
    WRITE
    MORE(complete8)
complete4:
    FMOVD.P 8(R1),F4
    // Only the low four bytes of each half multiply nonzero B lanes.
    VZIP1 V4.S4,V4.S4,V6.S4
    ZERO2
    LAST8
    WRITE
    MORE(complete4)
done:
    RET
