//go:build !purego

#include "textflag.h"

#include "wide_five_common.h"

// A=-3P, B=85P, H=(P+A)/2, J=(H+B)/2, C=85J, F=(J+C)/2,
// D=F-(-3)A, with low bytes on multiplication and full signed SHADD.
// With 4 or 6 columns, two extra registers shorten the lifetime of H
// and J. Their computation can start before all P,B dots are issued.
#define STEPN(q,p,v,m,size) \
	VMUL V30.B16,p.B16,V28.B16; VMUL V31.B16,p.B16,V29.B16; \
	VSHADD V28.B16,p.B16,V18.B16; q(0,v,m); \
	VSHADD V29.B16,V18.B16,V19.B16; q(size*4,28,m); \
	VMUL V31.B16,V19.B16,p.B16; q(size,29,m); \
	VSHADD p.B16,V19.B16,V18.B16; q(size*2,v,m); \
	VMLS V30.B16,V28.B16,V18.B16; q(size*3,18,m)

// All 32 registers are live with 8 columns. Retire P to H and B to J
// once their products have issued. C replaces H and F,D replace J.
#define STEP8(p,v) \
	VMUL V30.B16,p.B16,V28.B16; VMUL V31.B16,p.B16,V29.B16; \
	Q4(0,v,24); VSHADD V28.B16,p.B16,p.B16; \
	Q4(4,29,24); VSHADD V29.B16,p.B16,V29.B16; \
	Q2(16,28,24); VMUL V31.B16,V29.B16,p.B16; Q2(18,28,26); \
	VSHADD p.B16,V29.B16,V29.B16; Q4(8,v,24); \
	VMLS V30.B16,V28.B16,V29.B16; Q4(12,29,24)

// Recreate H, J and F on the accumulated int32s. Both subtracts must
// preserve D and A until their -3 multiples have been used. All five
// numerators are representable at the final signed shift.
#define RECOVER(p,b,c,d,a) \
	VSHADD a.S4,p.S4,V20.S4; VSHADD b.S4,V20.S4,V21.S4; \
	VSHADD c.S4,V21.S4,V22.S4; VSUB V20.S4,V22.S4,V20.S4; \
	VMLS V26.S4,d.S4,V20.S4; VSUB V22.S4,d.S4,d.S4; \
	VMLS V26.S4,a.S4,d.S4; VMLA V26.S4,p.S4,a.S4; \
	VMLA V26.S4,b.S4,p.S4; VMLA V26.S4,c.S4,V21.S4; \
	VSSHR $8,V20.S4,c.S4; VSSHR $8,d.S4,d.S4; VSSHR $8,a.S4,a.S4; \
	VSSHR $8,p.S4,p.S4; VSSHR $8,V21.S4,b.S4

TEXT ·five4(SB),NOSPLIT,$0-40
	INIT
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
	RECOVER(V0,V2,V4,V6,V8)
	RECOVER(V1,V3,V5,V7,V9)
	VST2.P [V0.D2,V1.D2],32(R0)
	VST2.P [V2.D2,V3.D2],32(R0)
	VST2.P [V4.D2,V5.D2],32(R0)
	VST2.P [V6.D2,V7.D2],32(R0)
	VST2.P [V8.D2,V9.D2],32(R0)
	SUBS $1,R3
	BNE row4
	RET

TEXT ·five6(SB),NOSPLIT,$0-40
	INIT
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
	RECOVER(V0,V3,V6,V9,V12)
	RECOVER(V1,V4,V7,V10,V13)
	RECOVER(V2,V5,V8,V11,V14)
	VST3.P [V0.D2,V1.D2,V2.D2],48(R0)
	VST3.P [V3.D2,V4.D2,V5.D2],48(R0)
	VST3.P [V6.D2,V7.D2,V8.D2],48(R0)
	VST3.P [V9.D2,V10.D2,V11.D2],48(R0)
	VST3.P [V12.D2,V13.D2,V14.D2],48(R0)
	SUBS $1,R3
	BNE row6
	RET

TEXT ·five8(SB),NOSPLIT,$0-40
	INIT
row8:
	RESET
	ZERO5(V0,V1,V2,V3,V4)
	ZERO5(V5,V6,V7,V8,V9)
	ZERO5(V10,V11,V12,V13,V14)
	ZERO5(V15,V16,V17,V18,V19)
depth8:
	LOAD_LEFT
	LOAD4
	STEP8(V20,20)
	LOAD4
	STEP8(V21,21)
	LOAD4
	STEP8(V22,22)
	LOAD4
	STEP8(V23,23)
	SUBS $1,R6
	BNE depth8
	VDUP R7,V26.S4
	RECOVER(V0,V4,V8,V12,V16)
	RECOVER(V1,V5,V9,V13,V17)
	RECOVER(V2,V6,V10,V14,V18)
	RECOVER(V3,V7,V11,V15,V19)
	VST4.P [V0.D2,V1.D2,V2.D2,V3.D2],64(R0)
	VST4.P [V4.D2,V5.D2,V6.D2,V7.D2],64(R0)
	VST4.P [V8.D2,V9.D2,V10.D2,V11.D2],64(R0)
	VST4.P [V12.D2,V13.D2,V14.D2,V15.D2],64(R0)
	VST4.P [V16.D2,V17.D2,V18.D2,V19.D2],64(R0)
	SUBS $1,R3
	BNE row8
	RET
