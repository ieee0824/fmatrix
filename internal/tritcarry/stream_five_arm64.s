//go:build arm64 && !purego

#include "textflag.h"

// Four independent ten-row blocks: V0..19 = 4 x [P,B,C,D,A].
// V20..23 are four consecutive left octet pairs, V24/V25 are scratch,
// V26/V27 hold -3/85. V28..31 are the current 32 inner positions of
// the right, shared across all four blocks.
#define START \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD m+24(FP),R3; MOVD k+32(FP),R4; MOVD rows+40(FP),R7; \
	VMOVI $253,V26.B16; VMOVI $85,V27.B16
#define ZERO5(a,b,c,d,e) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,d.B16; VMOVI $0,e.B16
#define FIRST MOVD R2,R5; MOVD R4,R6; ZERO5(V0,V1,V2,V3,V4)
#define FOUR \
	FIRST; ADD R4<<1,R1,R8; ADD R4<<2,R1,R9; ADD R4<<1,R9,R10; \
	ZERO5(V5,V6,V7,V8,V9); ZERO5(V10,V11,V12,V13,V14); ZERO5(V15,V16,V17,V18,V19)
#define DOT(d,q,b) WORD $(0x4e809400+((b)<<16)+((q)<<5)+(d))
#define MM(d,q,b) WORD $(0x4e80a400+((b)<<16)+((q)<<5)+(d))
#define RIGHT1 VLD4R.P 32(R5),[V28.D2,V29.D2,V30.D2,V31.D2]
#define ZIP(x,y) \
	VLD2.P 32(R5),[V24.B16,V25.B16]; \
	VZIP1 V25.D2,V24.D2,x.D2; VZIP2 V25.D2,V24.D2,y.D2
#define RIGHT2 ZIP(V28,V29); ZIP(V30,V31)

// Byte projections. A=-3P, B=85P, H=(P+A)/2, J=(B+H)/2,
// C=85J, F=(J+C)/2, D=F+3A. Reuse P for H,C and B for J,F,D.
#define STEP(op,base,v,q,b) \
	VMUL V26.B16,v.B16,V24.B16; VMUL V27.B16,v.B16,V25.B16; \
	op(base,q,b); VSHADD V24.B16,v.B16,v.B16; \
	op((base)+1,25,b); VSHADD V25.B16,v.B16,V25.B16; \
	op((base)+4,24,b); VMUL V27.B16,V25.B16,v.B16; \
	VSHADD v.B16,V25.B16,V25.B16; op((base)+2,q,b); \
	VMLS V26.B16,V24.B16,V25.B16; op((base)+3,25,b)
#define BLOCK(op,base,ptr) \
	VLD1.P 64(ptr),[V20.B16,V21.B16,V22.B16,V23.B16]; \
	STEP(op,base,V20,20,28); STEP(op,base,V21,21,29); \
	STEP(op,base,V22,22,30); STEP(op,base,V23,23,31)
#define ALL(op) BLOCK(op,0,R1); BLOCK(op,5,R8); BLOCK(op,10,R9); BLOCK(op,15,R10)

// MOVI V23.4S,#3. The exact signed halves precede the modular
// numerator arithmetic. Recover all trits with a final signed shift.
#define THREE WORD $0x4f000477
#define RECOVER(p,b,c,d,a) \
	VSHADD a.S4,p.S4,V20.S4; VSHADD b.S4,V20.S4,V21.S4; \
	VSHADD c.S4,V21.S4,V22.S4; VSUB V20.S4,V22.S4,V20.S4; \
	VMLS V23.S4,d.S4,V20.S4; VSUB V22.S4,d.S4,d.S4; \
	VMLS V23.S4,a.S4,d.S4; VMLA V23.S4,p.S4,a.S4; \
	VMLA V23.S4,b.S4,p.S4; VMLA V23.S4,c.S4,V21.S4; \
	VSSHR $8,V20.S4,c.S4; VSSHR $8,d.S4,d.S4; VSSHR $8,a.S4,a.S4; \
	VSSHR $8,p.S4,p.S4; VSSHR $8,V21.S4,b.S4

// SDOT yields two partial sums for each row. Combine two blocks into
// [even A, odd A, even B, odd B] before the five-projection recovery.
#define PAIR(p,b,c,d,a,x,y,z,w,v) \
	VADDP x.S4,p.S4,p.S4; VADDP y.S4,b.S4,b.S4; \
	VADDP z.S4,c.S4,c.S4; VADDP w.S4,d.S4,d.S4; VADDP v.S4,a.S4,a.S4; \
	RECOVER(p,b,c,d,a)
// ST4 {V[d].D,...,V[d+3].D}[lane], [R0], #32, then a fifth pair.
#define OUTLO(d,v) WORD $(0x0dbfa400+(d)); VST1.P v.D[0],8(R0)
#define OUTHI(d,v) WORD $(0x4dbfa400+(d)); VST1.P v.D[1],8(R0)
#define OUT2(p,b,c,d,a) \
	RECOVER(p,b,c,d,a); VST1.P [p.S4,b.S4,c.S4,d.S4],64(R0); VST1.P [a.S4],16(R0)

TEXT ·stream87One(SB),NOSPLIT,$0-48
	START
	CMP $40,R7
	BLO ten1
	CMP $40,R3
	BLO ten1
forty1:
	FOUR
inner1:
	RIGHT1
	ALL(DOT)
	SUBS $32,R6
	BNE inner1
	THREE
	PAIR(V0,V1,V2,V3,V4,V5,V6,V7,V8,V9)
	OUTLO(0,V4)
	OUTHI(0,V4)
	PAIR(V10,V11,V12,V13,V14,V15,V16,V17,V18,V19)
	OUTLO(10,V14)
	OUTHI(10,V14)
	MOVD R10,R1
	SUB $40,R3
	CMP $40,R3
	BHS forty1
	CBZ R3,done1
ten1:
	FIRST
short1:
	RIGHT1
	BLOCK(DOT,0,R1)
	SUBS $32,R6
	BNE short1
	THREE
	PAIR(V0,V1,V2,V3,V4,V0,V1,V2,V3,V4)
	OUTLO(0,V4)
	SUBS $10,R3
	BNE ten1
done1:
	RET

TEXT ·stream87Two(SB),NOSPLIT,$0-48
	START
	CMP $40,R7
	BLO ten2
	CMP $40,R3
	BLO ten2
forty2:
	FOUR
inner2:
	RIGHT2
	ALL(MM)
	SUBS $32,R6
	BNE inner2
	THREE
	OUT2(V0,V1,V2,V3,V4)
	OUT2(V5,V6,V7,V8,V9)
	OUT2(V10,V11,V12,V13,V14)
	OUT2(V15,V16,V17,V18,V19)
	MOVD R10,R1
	SUB $40,R3
	CMP $40,R3
	BHS forty2
	CBZ R3,done2
ten2:
	FIRST
short2:
	RIGHT2
	BLOCK(MM,0,R1)
	SUBS $32,R6
	BNE short2
	THREE
	OUT2(V0,V1,V2,V3,V4)
	SUBS $10,R3
	BNE ten2
done2:
	RET
