//go:build arm64 && !purego

#include "textflag.h"

// Each 18-row block has nine accumulators in the order P,W,V,U,Q,H,S,R,I.
// V18..21 hold two K8 pairs, V22 is temporary, V23..27 are byte constants.
// V28..31 are the same four right octets for both 18-row blocks.
#define START \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD pairs+24(FP),R3; MOVD singles+32(FP),R4; MOVD k+40(FP),R5; \
	VMOVI $3,V23.B16; VMOVI $28,V24.B16; VMOVI $9,V25.B16; \
	VMOVI $27,V26.B16; VMOVI $128,V27.B16
// MOVI V[d].4S,#42 before ADDP or #84 when consuming both columns.
#define BIAS1(d) WORD $(0x4f010540+(d))
#define BIAS2(d) WORD $(0x4f020680+(d))
#define FIRST(bias) \
	MOVD R2,R6; MOVD R5,R7; \
	VMOVI $0,V0.B16; bias(1); VMOVI $0,V2.B16; VMOVI $0,V3.B16; \
	VMOVI $0,V4.B16; VMOVI $0,V5.B16; VMOVI $0,V6.B16; \
	VMOVI $0,V7.B16; VMOVI $0,V8.B16
#define BOTH(bias) \
	ADD R5<<2,R1,R8; FIRST(bias); \
	VMOVI $0,V9.B16; bias(10); VMOVI $0,V11.B16; VMOVI $0,V12.B16; \
	VMOVI $0,V13.B16; VMOVI $0,V14.B16; VMOVI $0,V15.B16; \
	VMOVI $0,V16.B16; VMOVI $0,V17.B16
#define DOT(d,x,b) WORD $(0x4e809400+((b)<<16)+((x)<<5)+(d))
#define MM(d,x,b) WORD $(0x4e80a400+((b)<<16)+((x)<<5)+(d))
#define RIGHT1 VLD4R.P 32(R6),[V28.D2,V29.D2,V30.D2,V31.D2]
#define RIGHT2 \
	VLD2.P 32(R6),[V18.B16,V19.B16]; VLD2.P 32(R6),[V20.B16,V21.B16]; \
	VZIP1 V19.D2,V18.D2,V28.D2; VZIP2 V19.D2,V18.D2,V29.D2; \
	VZIP1 V21.D2,V20.D2,V30.D2; VZIP2 V21.D2,V20.D2,V31.D2

// Seven transforms. Compute V=28P independently of U=4P. P's register
// becomes U,I,R; the temporary holds V,W,S; Q stays live until H=27Q.
// I=U+128Q mod 256 flips U's high bit precisely for odd Q.
#define STEP(op,d,p,q,x,y,b) \
	op(d,x,b); VMUL V24.B16,p.B16,V22.B16; VSHL $2,p.B16,p.B16; \
	op(d+4,y,b); op(d+2,22,b); VMUL V23.B16,V22.B16,V22.B16; \
	op(d+3,x,b); VMLA V27.B16,q.B16,p.B16; \
	op(d+1,22,b); VMUL V25.B16,q.B16,V22.B16; \
	op(d+8,x,b); VMUL V23.B16,q.B16,p.B16; VMUL V26.B16,q.B16,q.B16; \
	op(d+6,22,b); op(d+7,x,b); op(d+5,y,b)
#define BLOCK(op,d,ptr) \
	VLD1.P 64(ptr),[V18.B16,V19.B16,V20.B16,V21.B16]; \
	STEP(op,d,V18,V19,18,19,28); STEP(op,d,V20,V21,20,21,29); \
	VLD1.P 64(ptr),[V18.B16,V19.B16,V20.B16,V21.B16]; \
	STEP(op,d,V18,V19,18,19,30); STEP(op,d,V20,V21,20,21,31)

// MOVI .4S constants 3,4,5. SQDMULH computes floor(3*(W+84)/256).
// U is a multiple of 4, so adding floor(U/256) with SSRA is exact.
// The W-3V numerator retains 84, discarded by the signed shift.
// Start R-Q in parallel with the high product; its chain through 5H
// meets U-I only after the original I has been consumed.
#define FACTORS \
	WORD $0x4f00047c; WORD $0x4f00049d; WORD $0x4f0004be; \
	VSHL $23,V28.S4,V31.S4
#define RECOVER(d,p,w,v,u,q,h,s,r,i) \
	WORD $(0x4ebfb412+(((d)+1)<<5)); VSUB q.S4,r.S4,V22.S4; \
	VMLS V28.S4,v.S4,w.S4; WORD $(0x4f381412+(((d)+3)<<5)); \
	VMLS V28.S4,u.S4,v.S4; VSUB s.S4,V22.S4,V22.S4; \
	VSSHR $8,w.S4,V19.S4; VMLS V29.S4,i.S4,v.S4; \
	VMLA V30.S4,h.S4,V22.S4; VSUB i.S4,u.S4,i.S4; \
	VMLS V28.S4,s.S4,h.S4; VMLS V29.S4,p.S4,u.S4; \
	VSUB i.S4,V22.S4,V22.S4; VMLS V28.S4,r.S4,s.S4; \
	VSSHR $8,v.S4,V20.S4; VMLS V28.S4,q.S4,r.S4; VSSHR $8,u.S4,V21.S4; \
	VSSHR $8,V22.S4,q.S4; VSSHR $8,h.S4,h.S4; VSSHR $8,s.S4,s.S4; \
	VSSHR $8,r.S4,r.S4; VSSHR $7,i.S4,i.S4
#define LOW RECOVER(0,V0,V1,V2,V3,V4,V5,V6,V7,V8)
#define HIGH RECOVER(9,V9,V10,V11,V12,V13,V14,V15,V16,V17)

// Pairwise add the two dot-product halves. For the 36-row path the
// lower 64 bits belong to block one and the upper 64 bits to block two.
#define MERGE(a,b,c,d,e,f,g,h,i) \
	VADDP a.S4,V0.S4,V0.S4; VADDP b.S4,V1.S4,V1.S4; \
	VADDP c.S4,V2.S4,V2.S4; VADDP d.S4,V3.S4,V3.S4; \
	VADDP e.S4,V4.S4,V4.S4; VADDP f.S4,V5.S4,V5.S4; \
	VADDP g.S4,V6.S4,V6.S4; VADDP h.S4,V7.S4,V7.S4; VADDP i.S4,V8.S4,V8.S4
// ST4 of one D lane, twice per 18-row group, then the final two rows.
#define LO WORD $0x0dbfa412; WORD $0x0dbfa404; VST1.P V8.D[0],8(R0)
#define HI WORD $0x4dbfa412; WORD $0x4dbfa404; VST1.P V8.D[1],8(R0)
#define DOT18 MERGE(V0,V1,V2,V3,V4,V5,V6,V7,V8); LOW; LO
#define DOT36 MERGE(V9,V10,V11,V12,V13,V14,V15,V16,V17); LOW; LO; HI
#define STORE(a,b,c,d,e) \
	VST1.P [V18.S4,V19.S4,V20.S4,V21.S4],64(R0); \
	VST1.P [a.S4,b.S4,c.S4,d.S4],64(R0); VST1.P [e.S4],16(R0)
#define MM18 LOW; STORE(V4,V5,V6,V7,V8)
#define MM36 MM18; HIGH; STORE(V13,V14,V15,V16,V17)

#define READER(op,bias,right,out18,out36) \
	START; CBZ R3,tail; \
rows36: BOTH(bias); \
inner36: right; BLOCK(op,0,R1); BLOCK(op,9,R8); \
	SUBS $32,R7; BNE inner36; \
	FACTORS; out36; MOVD R8,R1; SUBS $1,R3; BNE rows36; \
tail: CBZ R4,done; \
rows18: FIRST(bias); \
inner18: right; BLOCK(op,0,R1); SUBS $32,R7; BNE inner18; \
	FACTORS; out18; SUBS $1,R4; BNE rows18; \
done: RET

TEXT ·streamNineDot(SB),NOSPLIT,$0-48
	READER(DOT,BIAS1,RIGHT1,DOT18,DOT36)

TEXT ·streamNineMM(SB),NOSPLIT,$0-48
	READER(MM,BIAS2,RIGHT2,MM18,MM36)
