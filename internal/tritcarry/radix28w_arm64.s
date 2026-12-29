//go:build !purego

#include "textflag.h"
#include "wide_five_common.h"

// P=a-3b+9c+28d+84e. Keep the five groups of Q=n/2 accumulators
// in P,B,C,T,A order so the epilogue writes a,b,c,d,e in place.
// V26 and V27 are persistent byte multipliers -3 and 28.
// V28..31 are the 64-byte lookup table, or free for Shift28.
#define START28 \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD w+16(FP),R2; \
	MOVD blocks+24(FP),R3; MOVD k+32(FP),R4; \
	VMOVI $253,V26.B16; VMOVI $28,V27.B16
#define TABLE28 \
	MOVD tab+40(FP),R7; VLD1 (R7),[V28.B16,V29.B16,V30.B16,V31.B16]

// Go's assembler has SRSHR but not URSHR or SSRA.
// URSHR Vd.16B,Vx.16B,#2 can produce index 64. TBL writes zero then.
// SSRA Vd.16B,Vd.16B,#3 adds a signed *unrounded* arithmetic shift.
#define INDEX28(d,x) WORD $(0x6f0e2400+((x)<<5)+(d))
#define ADD8TH(d) WORD $(0x4f0d1400+((d)<<5)+(d))
#define LOOK28(r) VTBL r.B16,[V28.B16,V29.B16,V30.B16,V31.B16],r.B16
#define LOOK_PAIR(x,y,i,j) \
	INDEX28(20,i); INDEX28(21,j); LOOK28(V20); LOOK28(V21)
#define SHIFT_PAIR(x,y,i,j) \
	VSRSHR $2,x.B16,V20.B16; VSRSHR $2,y.B16,V21.B16; \
	ADD8TH(20); ADD8TH(21); \
	VSRSHR $3,V20.B16,V20.B16; VSRSHR $3,V21.B16,V21.B16; \
	VSHL $4,V20.B16,V20.B16; VSHL $4,V21.B16,V21.B16

// Four or six columns. Start two independent T chains at a time.
// The T register is consumed first as T, then as C=T-28P, then B=-3C.
#define CORE28(q,p,i,t,j,m,size) \
	VMUL V26.B16,p.B16,V15.B16; q(0,i,m); q(size*3,j,m); \
	VMLS V27.B16,p.B16,t.B16; q(size*4,15,m); q(size*2,j,m); \
	VMUL V26.B16,t.B16,t.B16; q(size,j,m)
#define LEFT28 VLD1.P 64(R1),[V16.B16,V17.B16,V18.B16,V19.B16]
#define RIGHT4 VLD1.P 64(R5),[V22.B16,V23.B16,V24.B16,V25.B16]
#define RIGHT3 VLD1.P 48(R5),[V22.B16,V23.B16,V24.B16]
#define QUAD28(p,i,t,j,m) CORE28(Q2,p,i,t,j,m,2)
#define SIX28(p,i,t,j) RIGHT3; CORE28(Q3,p,i,t,j,22,3)

// Eight columns with the table use all 32 registers: 20 results,
// P and T, four right pairs, two constants and four table registers.
// Once P and T are consumed, overwrite P by A and T by C and B.
#define LOOK_EIGHT \
	FMOVQ.P 16(R1),F20; RIGHT4; INDEX28(21,20); \
	Q2(0,20,22); LOOK28(V21); Q2(2,20,24); Q4(12,21,22); \
	VMLS V27.B16,V20.B16,V21.B16; VMUL V26.B16,V20.B16,V20.B16; \
	Q4(8,21,22); VMUL V26.B16,V21.B16,V21.B16; \
	Q4(16,20,22); Q4(4,21,22)

// Shift28 can load all four P vectors at once. Interleave shifts
// with products and keep A live until its second pair of products.
#define SHIFT_EIGHT(p,i) \
	RIGHT4; VSRSHR $2,p.B16,V20.B16; VMUL V26.B16,p.B16,V21.B16; \
	ADD8TH(20); Q2(0,i,22); VSRSHR $3,V20.B16,V20.B16; \
	Q2(2,i,24); VSHL $4,V20.B16,V20.B16; Q2(16,21,22); \
	Q4(12,20,22); VMLS V27.B16,p.B16,V20.B16; Q2(18,21,24); \
	Q4(8,20,22); VMUL V26.B16,V20.B16,V20.B16; Q4(4,20,22)

// MOVI V24.4S,#3 and MOVI V25.4S,#7. T has a factor 16.
// V20 = Z = 4P-7T. All four final >>8 numerators are signed int32.
#define FACTORS28 WORD $0x4f000478; WORD $0x4f0004f9
#define UNPACK28(p,b,c,t,a) \
	VSHL $2,p.S4,V20.S4; VMLA V24.S4,p.S4,a.S4; \
	VMLS V25.S4,t.S4,V20.S4; VMUL V24.S4,b.S4,p.S4; \
	VSSHR $8,a.S4,a.S4; VSSHR $4,t.S4,t.S4; \
	VADD V20.S4,p.S4,p.S4; VMLA V24.S4,c.S4,b.S4; \
	VMLA V25.S4,V20.S4,c.S4; VMLS V24.S4,a.S4,t.S4; \
	VSSHR $8,p.S4,p.S4; VSSHR $8,b.S4,b.S4; VSSHR $8,c.S4,c.S4

#define LOOKUP28
#define PROJECT2 LOOK_PAIR
#define WIDTH8 LOOK_EIGHT; LOOK_EIGHT; LOOK_EIGHT; LOOK_EIGHT
#include "radix28w_body.h"
#undef WIDTH8
#undef PROJECT2
#undef LOOKUP28

#define PROJECT2 SHIFT_PAIR
#define WIDTH8 \
	VLD1.P 64(R1),[V28.B16,V29.B16,V30.B16,V31.B16]; \
	SHIFT_EIGHT(V28,28); SHIFT_EIGHT(V29,29); SHIFT_EIGHT(V30,30); SHIFT_EIGHT(V31,31)
#include "radix28w_body.h"
