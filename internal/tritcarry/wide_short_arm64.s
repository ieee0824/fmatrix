//go:build !purego

#include "textflag.h"
#include "wide_five_common.h"

// The Go assembler lacks SHSUB. These encodings compute (a-b)>>1
// before narrowing the lanes. The left half difference is exact.
#define DIFF8(d,a,b) WORD $(0x4e202400+((b)<<16)+((a)<<5)+(d))
#define DIFF32(d,a,b) WORD $(0x4ea02400+((b)<<16)+((a)<<5)+(d))

// P has weights 1,3,9,27,84. A=-3P and B=85P are independent.
// H=half(A,B), J=(H-P)/2, L=J/4. C=B+83L and D=L+3A are independent.
// Once the products with B are issued, overwrite B by C and L by D.
#define PROJECT(q,p,v,m,size,h,hn,factor) \
	VMUL V30.B16,p.B16,V28.B16; VMUL V31.B16,p.B16,V29.B16; \
	VSHADD V29.B16,V28.B16,h.B16; q(0,v,m); \
	DIFF8(hn,hn,v); q(size*4,28,m); \
	VSSHR $2,h.B16,h.B16; q(size,29,m); \
	VMLA factor.B16,h.B16,V29.B16; VMLS V30.B16,V28.B16,h.B16; \
	q(size*2,29,m); q(size*3,hn,m)
#define STEPN(q,p,v,m,size) PROJECT(q,p,v,m,size,V18,18,V17)
#define STEP8(p,v) PROJECT(Q4,p,v,24,4,V23,23,V22)

// Rebuild H and L. Put each shifted output directly in its row pair.
#define RECOVER(pn,p,b,c,d,a) \
	VSHADD a.S4,b.S4,V20.S4; DIFF32(21,20,pn); VSSHR $2,V21.S4,V21.S4; \
	VSUB V20.S4,V21.S4,V20.S4; VMLS V26.S4,c.S4,V20.S4; \
	VMLS V26.S4,d.S4,c.S4; VSUB V21.S4,d.S4,d.S4; \
	VMLS V26.S4,a.S4,d.S4; VMLA V26.S4,p.S4,a.S4; VMLA V26.S4,b.S4,p.S4; \
	VSSHR $8,V20.S4,b.S4; VSSHR $8,c.S4,c.S4; VSSHR $8,d.S4,d.S4; \
	VSSHR $8,a.S4,a.S4; VSSHR $8,p.S4,p.S4

TEXT ·short4(SB),NOSPLIT,$0-40
	INIT
	VMOVI $83,V17.B16
row4:
	RESET
	ZERO5(V0,V1,V2,V3,V4)
	ZERO5(V5,V6,V7,V8,V9)
depth4:
	LOAD_LEFT
	LOAD4
	STEPN(Q2,V20,20,24,2)
	STEPN(Q2,V21,21,26,2)
	LOAD4
	STEPN(Q2,V22,22,24,2)
	STEPN(Q2,V23,23,26,2)
	SUBS $1,R6
	BNE depth4
	VDUP R7,V26.S4
	RECOVER(0,V0,V2,V4,V6,V8)
	RECOVER(1,V1,V3,V5,V7,V9)
	VST2.P [V0.D2,V1.D2],32(R0)
	VST2.P [V2.D2,V3.D2],32(R0)
	VST2.P [V4.D2,V5.D2],32(R0)
	VST2.P [V6.D2,V7.D2],32(R0)
	VST2.P [V8.D2,V9.D2],32(R0)
	SUBS $1,R3
	BNE row4
	RET

TEXT ·short6(SB),NOSPLIT,$0-40
	INIT
	VMOVI $83,V17.B16
row6:
	RESET
	ZERO5(V0,V1,V2,V3,V4)
	ZERO5(V5,V6,V7,V8,V9)
	ZERO5(V10,V11,V12,V13,V14)
depth6:
	LOAD_LEFT
	LOAD3
	STEPN(Q3,V20,20,24,3)
	LOAD3
	STEPN(Q3,V21,21,24,3)
	LOAD3
	STEPN(Q3,V22,22,24,3)
	LOAD3
	STEPN(Q3,V23,23,24,3)
	SUBS $1,R6
	BNE depth6
	VDUP R7,V26.S4
	RECOVER(0,V0,V3,V6,V9,V12)
	RECOVER(1,V1,V4,V7,V10,V13)
	RECOVER(2,V2,V5,V8,V11,V14)
	VST3.P [V0.D2,V1.D2,V2.D2],48(R0)
	VST3.P [V3.D2,V4.D2,V5.D2],48(R0)
	VST3.P [V6.D2,V7.D2,V8.D2],48(R0)
	VST3.P [V9.D2,V10.D2,V11.D2],48(R0)
	VST3.P [V12.D2,V13.D2,V14.D2],48(R0)
	SUBS $1,R3
	BNE row6
	RET

TEXT ·short8(SB),NOSPLIT,$0-40
	INIT
	VMOVI $83,V22.B16
row8:
	RESET
	ZERO5(V0,V1,V2,V3,V4)
	ZERO5(V5,V6,V7,V8,V9)
	ZERO5(V10,V11,V12,V13,V14)
	ZERO5(V15,V16,V17,V18,V19)
depth8:
	FLDPQ.P 32(R1),(F20,F21)
	LOAD4
	STEP8(V20,20)
	LOAD4
	STEP8(V21,21)
	FLDPQ.P 32(R1),(F20,F21)
	LOAD4
	STEP8(V20,20)
	LOAD4
	STEP8(V21,21)
	SUBS $1,R6
	BNE depth8
	VDUP R7,V26.S4
	RECOVER(0,V0,V4,V8,V12,V16)
	RECOVER(1,V1,V5,V9,V13,V17)
	RECOVER(2,V2,V6,V10,V14,V18)
	RECOVER(3,V3,V7,V11,V15,V19)
	VST4.P [V0.D2,V1.D2,V2.D2,V3.D2],64(R0)
	VST4.P [V4.D2,V5.D2,V6.D2,V7.D2],64(R0)
	VST4.P [V8.D2,V9.D2,V10.D2,V11.D2],64(R0)
	VST4.P [V12.D2,V13.D2,V14.D2,V15.D2],64(R0)
	VST4.P [V16.D2,V17.D2,V18.D2,V19.D2],64(R0)
	SUBS $1,R3
	BNE row8
	RET
