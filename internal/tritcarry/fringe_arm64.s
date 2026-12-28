//go:build arm64 && !purego

#include "textflag.h"

// V0:V23 = up to six sums, one vector per output column. V24:V26
// hold the code bytes, V27 is temporary, V28:V31 read the raw right.
// SDOT and signed rounding right shift on all 16 signed byte lanes.
#define DOT(d,a,b) WORD $(0x4e809400+((b)<<16)+((a)<<5)+(d))
#define ROUND(a,s) WORD $(0x4f002400+((16-(s))<<16)+((a)<<5)+27)
#define ZERO1(a,b,c,d) VMOVI $0,a.B16
#define ZERO2(a,b,c,d) ZERO1(a,b,c,d); VMOVI $0,b.B16
#define ZERO4(a,b,c,d) ZERO2(a,b,c,d); ZERO2(c,d,a,b)
#define LOAD1 FMOVQ.P 16(R2),F28
#define LOAD2 VLD2.P 32(R2),[V28.B16,V29.B16]
#define LOAD4 VLD4.P 64(R2),[V28.B16,V29.B16,V30.B16,V31.B16]
#define MAC1(d,x) DOT(d,x,28)
#define MAC2(d,x) MAC1(d,x); DOT(d+1,x,29)
#define MAC4(d,x) MAC2(d,x); DOT(d+2,x,30); DOT(d+3,x,31)
#define SUM1(a,b,c,d) VADDP a.S4,a.S4,a.S4; VADDP a.S4,a.S4,a.S4
#define SUM2(a,b,c,d) VADDP b.S4,a.S4,a.S4; VADDP a.S4,a.S4,a.S4
#define SUM4(a,b,c,d) \
	VADDP b.S4,a.S4,a.S4; VADDP d.S4,c.S4,c.S4; VADDP c.S4,a.S4,a.S4
#define SAVE1(i) VST1.P i.S[0],4(R0)
#define SAVE2(i) VST1.P i.D[0],8(R0)
#define SAVE4(i) VST1.P [i.S4],16(R0)

#define FOUR(f) \
	f(V0,V1,V2,V3); f(V4,V5,V6,V7); \
	f(V8,V9,V10,V11); f(V12,V13,V14,V15)
#define SIX(f) FOUR(f); f(V16,V17,V18,V19); f(V20,V21,V22,V23)
#define SUB4(a,b) VSHL $2,b.S4,V27.S4; VSUB V27.S4,a.S4,a.S4

// t=1. Extract three high digits by shifting the next digit to
// the top two bits. The last stays scaled by 64 until the end.
#define ONE(label,z,right,mac,sum,save) \
	FOUR(z); \
label: FMOVQ.P 16(R1),F24; right; \
	ROUND(24,6); mac(0,27); VSHL $2,V24.B16,V27.B16; right; \
	ROUND(27,6); mac(4,27); VSHL $4,V24.B16,V27.B16; right; \
	ROUND(27,6); mac(8,27); VSHL $6,V24.B16,V27.B16; right; \
	mac(12,27); SUBS $64,R3; BNE label; \
	FOUR(sum); VSSHR $6,V12.S4,V12.S4; VADD V4.S4,V0.S4,V0.S4; \
	VADD V12.S4,V8.S4,V8.S4; VADD V8.S4,V0.S4,V0.S4; save(V0); RET

// t=2. The first right group sees a,4a+b. The next sees
// 64c+16d,64d. The row pairs (a,c) and (b,d) share one byte.
#define TWO(label,z,right,mac,sum,save) \
	FOUR(z); \
label: FMOVQ.P 16(R1),F24; right; \
	ROUND(24,6); mac(0,27); ROUND(24,4); mac(4,27); \
	VSHL $4,V24.B16,V27.B16; right; mac(8,27); \
	VSHL $6,V24.B16,V27.B16; mac(12,27); SUBS $32,R3; BNE label; \
	FOUR(sum); VSSHR $2,V12.S4,V26.S4; SUB4(V4,V0); \
	VSUB V26.S4,V8.S4,V8.S4; VSSHR $6,V12.S4,V12.S4; \
	VSSHR $6,V8.S4,V8.S4; VADD V12.S4,V4.S4,V4.S4; \
	VADD V8.S4,V0.S4,V0.S4; save(V0); save(V4); RET

// t=3. The first three right groups each consume all three rows.
// The remaining columns are encoded in the three low digits. Even
// with n=4 the 24 accumulators and eight operands fit in registers.
#define TOP3(x,mac) \
	ROUND(x,6); mac(0,27); ROUND(x,4); mac(4,27); ROUND(x,2); mac(8,27)
#define THREE(label,z,right,mac,sum,save) \
	SIX(z); \
label: VLD1.P 48(R1),[V24.B16,V25.B16,V26.B16]; \
	right; TOP3(24,mac); right; TOP3(25,mac); right; TOP3(26,mac); \
	right; VSHL $6,V24.B16,V27.B16; mac(12,27); \
	VSHL $6,V25.B16,V27.B16; mac(16,27); \
	VSHL $6,V26.B16,V27.B16; mac(20,27); \
	SUBS $64,R3; BNE label; \
	SIX(sum); SUB4(V8,V4); SUB4(V4,V0); \
	VSSHR $6,V12.S4,V12.S4; VSSHR $6,V16.S4,V16.S4; VSSHR $6,V20.S4,V20.S4; \
	VADD V12.S4,V0.S4,V0.S4; VADD V16.S4,V4.S4,V4.S4; \
	VADD V20.S4,V8.S4,V8.S4; save(V0); save(V4); save(V8); RET

// t=4. Apply all four projections to the same right. Remove the
// contributions of preceding rows only after the complete reduction.
#define BLOCK4(label,z,right,mac,sum,save) \
	FOUR(z); \
label: FMOVQ.P 16(R1),F24; right; TOP3(24,mac); mac(12,24); \
	SUBS $16,R3; BNE label; \
	FOUR(sum); SUB4(V12,V8); SUB4(V8,V4); SUB4(V4,V0); \
	save(V0); save(V4); save(V8); save(V12); RET

TEXT ·fringeDot(SB),NOSPLIT,$0-48
	MOVD dst+0(FP),R0
	MOVD z+8(FP),R1
	MOVD b+16(FP),R2
	MOVD k+32(FP),R3
	MOVD t+24(FP),R4
	MOVD n+40(FP),R5
	CMP $4,R5
	BEQ width4
	CMP $2,R5
	BEQ width2
width1:
	CMP $1,R4
	BEQ t1n1
	CMP $2,R4
	BEQ t2n1
	CMP $3,R4
	BEQ t3n1
t4n1:
	BLOCK4(inner4x1,ZERO1,LOAD1,MAC1,SUM1,SAVE1)
t3n1:
	THREE(inner3x1,ZERO1,LOAD1,MAC1,SUM1,SAVE1)
t2n1:
	TWO(inner2x1,ZERO1,LOAD1,MAC1,SUM1,SAVE1)
t1n1:
	ONE(inner1x1,ZERO1,LOAD1,MAC1,SUM1,SAVE1)
width2:
	CMP $1,R4
	BEQ t1n2
	CMP $2,R4
	BEQ t2n2
	CMP $3,R4
	BEQ t3n2
t4n2:
	BLOCK4(inner4x2,ZERO2,LOAD2,MAC2,SUM2,SAVE2)
t3n2:
	THREE(inner3x2,ZERO2,LOAD2,MAC2,SUM2,SAVE2)
t2n2:
	TWO(inner2x2,ZERO2,LOAD2,MAC2,SUM2,SAVE2)
t1n2:
	ONE(inner1x2,ZERO2,LOAD2,MAC2,SUM2,SAVE2)
width4:
	CMP $1,R4
	BEQ t1n4
	CMP $2,R4
	BEQ t2n4
	CMP $3,R4
	BEQ t3n4
t4n4:
	BLOCK4(inner4x4,ZERO4,LOAD4,MAC4,SUM4,SAVE4)
t3n4:
	THREE(inner3x4,ZERO4,LOAD4,MAC4,SUM4,SAVE4)
t2n4:
	TWO(inner2x4,ZERO4,LOAD4,MAC4,SUM4,SAVE4)
t1n4:
	ONE(inner1x4,ZERO4,LOAD4,MAC4,SUM4,SAVE4)
