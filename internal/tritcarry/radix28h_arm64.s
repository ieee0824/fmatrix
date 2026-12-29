//go:build arm64 && !purego

#include "textflag.h"

// Four groups of ten rows, each retaining five vector sums [P,B,C,T,A].
// R1/R8/R9/R10 step by two left bytes per inner position. R5 reads
// consecutive right rows, with no expanded right buffer.
#define START \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD m+24(FP),R3; MOVD k+32(FP),R4
#define START_LOOKUP \
	START; MOVD lut+40(FP),R7; VLD1 (R7),[V24.B16,V25.B16,V26.B16,V27.B16]; \
	VMOVI $253,V28.B16; VMOVI $28,V29.B16
#define START_SHIFT START; VMOVI $253,V26.B16; VMOVI $28,V27.B16
#define ZERO5(a,b,c,d,e) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16; VMOVI $0,e.B16
#define FIRST MOVD R2,R5; MOVD R4,R6; ZERO5(V0,V1,V2,V3,V4)
#define FOUR \
	FIRST; ADD R4<<1,R1,R8; ADD R4<<2,R1,R9; ADD R4<<1,R9,R10; \
	ZERO5(V5,V6,V7,V8,V9); ZERO5(V10,V11,V12,V13,V14); ZERO5(V15,V16,V17,V18,V19)
#define DOT(d,q,b) WORD $(0x4e809400+((b)<<16)+((q)<<5)+(d))
#define MM(d,q,b) WORD $(0x4e80a400+((b)<<16)+((q)<<5)+(d))
#define ZIP(a,b,x,y) \
	VLD2.P 32(R5),[a.B16,b.B16]; VZIP1 b.D2,a.D2,x.D2; VZIP2 b.D2,a.D2,y.D2

// Two octets in flight. X,Y hold P, U,V hold T. After both have
// been consumed, U,V become C=T-28P and X,Y become A=-3P.
// C finally becomes B=-3C. All five products use signed bytes.
#define FINISH(op,d,x,y,u,v,i,j,l,r,g,h,f,w) \
	op((d)+3,l,g); op((d)+3,r,h); \
	VMLS w.B16,x.B16,u.B16; VMLS w.B16,y.B16,v.B16; \
	VMUL f.B16,x.B16,x.B16; VMUL f.B16,y.B16,y.B16; \
	op((d)+2,l,g); op((d)+2,r,h); \
	VMUL f.B16,u.B16,u.B16; VMUL f.B16,v.B16,v.B16; \
	op((d)+4,i,g); op((d)+4,j,h); op((d)+1,l,g); op((d)+1,r,h)

// URSHR #2 on the unsigned byte. -2 and -1 produce index 64,
// deliberately outside the table: TBL returns zero for those lanes.
#define INDEX(d,x) WORD $(0x6f0e2400+((x)<<5)+(d))
#define TBL(v) VTBL v.B16,[V24.B16,V25.B16,V26.B16,V27.B16],v.B16
#define LOOKUP(op,d,ptr) \
	FLDPQ.P 32(ptr),(F20,F21); INDEX(22,20); INDEX(23,21); \
	op(d,20,30); op(d,21,31); TBL(V22); TBL(V23); \
	FINISH(op,d,V20,V21,V22,V23,20,21,22,23,30,31,V28,V29)
#define LOOKUP1 VLD2R.P 16(R5),[V30.D2,V31.D2]
#define LOOKUP2 ZIP(V22,V23,V30,V31)

// Signed SSRA #3 is not rounded. Round the two outside shifts only.
#define SSRA(x) WORD $(0x4f0d1400+((x)<<5)+(x))
#define SHIFT2(op,d,x,y,i,j,g,h) \
	VSRSHR $2,x.B16,V24.B16; VSRSHR $2,y.B16,V25.B16; \
	op(d,i,g); op(d,j,h); SSRA(24); SSRA(25); \
	VSRSHR $3,V24.B16,V24.B16; VSRSHR $3,V25.B16,V25.B16; \
	VSHL $4,V24.B16,V24.B16; VSHL $4,V25.B16,V25.B16; \
	FINISH(op,d,x,y,V24,V25,i,j,24,25,g,h,V26,V27)
#define SHIFT(op,d,ptr) \
	VLD1.P 64(ptr),[V20.B16,V21.B16,V22.B16,V23.B16]; \
	SHIFT2(op,d,V20,V21,20,21,28,29); SHIFT2(op,d,V22,V23,22,23,30,31)
#define SHIFT_RIGHT1 VLD4R.P 32(R5),[V28.D2,V29.D2,V30.D2,V31.D2]
#define SHIFT_RIGHT2 ZIP(V24,V25,V28,V29); ZIP(V24,V25,V30,V31)
#define ALL(block,op) block(op,0,R1); block(op,5,R8); block(op,10,R9); block(op,15,R10)

// MOVI V22.4S,#7; MOVI V23.4S,#3. Numerators may wrap before
// all the terms have been added. Only the exact final values shift.
#define COEFF WORD $0x4f0004f6; WORD $0x4f000477
#define RECOVER(p,b,c,t,a) \
	VMLA V23.S4,p.S4,a.S4; VSHL $2,p.S4,p.S4; \
	VMLS V22.S4,t.S4,p.S4; VSSHR $8,a.S4,a.S4; VSSHR $4,t.S4,t.S4; \
	VMOV p.B16,V20.B16; VMLA V23.S4,b.S4,p.S4; VMLA V23.S4,c.S4,b.S4; \
	VMLA V22.S4,V20.S4,c.S4; VMLS V23.S4,a.S4,t.S4; \
	VSSHR $8,p.S4,p.S4; VSSHR $8,b.S4,b.S4; VSSHR $8,c.S4,c.S4

// SDOT computes two four-element partial sums for each result.
// Merge two groups before decoding as [even0,odd0,even1,odd1].
#define PAIR(p,b,c,t,a,x,y,z,w,v) \
	VADDP x.S4,p.S4,p.S4; VADDP y.S4,b.S4,b.S4; \
	VADDP z.S4,c.S4,c.S4; VADDP w.S4,t.S4,t.S4; VADDP v.S4,a.S4,a.S4; \
	RECOVER(p,b,c,t,a)
// ST4 {V[d].D,...,V[d+3].D}[lane], [R0], #32, then the fifth pair.
#define LO(d,v) WORD $(0x0dbfa400+(d)); VST1.P v.D[0],8(R0)
#define HI(d,v) WORD $(0x4dbfa400+(d)); VST1.P v.D[1],8(R0)
#define ONE40 \
	COEFF; PAIR(V0,V1,V2,V3,V4,V5,V6,V7,V8,V9); LO(0,V4); HI(0,V4); \
	PAIR(V10,V11,V12,V13,V14,V15,V16,V17,V18,V19); LO(10,V14); HI(10,V14)
#define ONE10 COEFF; PAIR(V0,V1,V2,V3,V4,V0,V1,V2,V3,V4); LO(0,V4)
#define OUT2(p,b,c,t,a) \
	RECOVER(p,b,c,t,a); VST1.P [p.S4,b.S4,c.S4,t.S4],64(R0); VST1.P [a.S4],16(R0)
#define TWO10 COEFF; OUT2(V0,V1,V2,V3,V4)
#define TWO40 \
	TWO10; OUT2(V5,V6,V7,V8,V9); OUT2(V10,V11,V12,V13,V14); OUT2(V15,V16,V17,V18,V19)
#define ADVANCE MOVD R10,R1; SUB $40,R3; CMP $40,R3

TEXT ·lookup28One(SB),NOSPLIT,$0-48
	START_LOOKUP
	CMP $40,R3
	BLO lt1
lf1:
	FOUR
li1:
	LOOKUP1
	ALL(LOOKUP,DOT)
	SUBS $16,R6
	BNE li1
	ONE40
	ADVANCE
	BHS lf1
	CBZ R3,le1
lt1:
	FIRST
ls1:
	LOOKUP1
	LOOKUP(DOT,0,R1)
	SUBS $16,R6
	BNE ls1
	ONE10
	SUBS $10,R3
	BNE lt1
le1:
	RET

TEXT ·lookup28Two(SB),NOSPLIT,$0-48
	START_LOOKUP
	CMP $40,R3
	BLO lt2
lf2:
	FOUR
li2:
	LOOKUP2
	ALL(LOOKUP,MM)
	SUBS $16,R6
	BNE li2
	TWO40
	ADVANCE
	BHS lf2
	CBZ R3,le2
lt2:
	FIRST
ls2:
	LOOKUP2
	LOOKUP(MM,0,R1)
	SUBS $16,R6
	BNE ls2
	TWO10
	SUBS $10,R3
	BNE lt2
le2:
	RET

TEXT ·shift28One(SB),NOSPLIT,$0-40
	START_SHIFT
	CMP $40,R3
	BLO st1
sf1:
	FOUR
si1:
	SHIFT_RIGHT1
	ALL(SHIFT,DOT)
	SUBS $32,R6
	BNE si1
	ONE40
	ADVANCE
	BHS sf1
	CBZ R3,se1
st1:
	FIRST
ss1:
	SHIFT_RIGHT1
	SHIFT(DOT,0,R1)
	SUBS $32,R6
	BNE ss1
	ONE10
	SUBS $10,R3
	BNE st1
se1:
	RET

TEXT ·shift28Two(SB),NOSPLIT,$0-40
	START_SHIFT
	CMP $40,R3
	BLO st2
sf2:
	FOUR
si2:
	SHIFT_RIGHT2
	ALL(SHIFT,MM)
	SUBS $32,R6
	BNE si2
	TWO40
	ADVANCE
	BHS sf2
	CBZ R3,se2
st2:
	FIRST
ss2:
	SHIFT_RIGHT2
	SHIFT(MM,0,R1)
	SUBS $32,R6
	BNE ss2
	TWO10
	SUBS $10,R3
	BNE st2
se2:
	RET

#define ROUTE_ONE ·routeLookupOne
#define ROUTE_TWO ·routeLookupTwo
#define ROUTE_START START_LOOKUP
#define ROUTE_RIGHT1 LOOKUP1
#define ROUTE_RIGHT2 LOOKUP2
#define ROUTE_ALL(op) ALL(LOOKUP,op)
#define ROUTE_BLOCK(op,d,ptr) LOOKUP(op,d,ptr)
#define ROUTE_COEFF COEFF
#define ROUTE_STEP $16
#define ROUTE_LOW(d,v) LO(d,v)
#define ROUTE_HIGH(d,v) HI(d,v)
#include "route28_body.h"
