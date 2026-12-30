//go:build arm64 && !purego

#include "textflag.h"

// Exact on validated groups. Other groups need a later Repair28 pass.
// V0..19 store up to four [P,Q,R,S,U]
// accumulators. V20,V21 are two loaded octets each. Keep the four
// byte constants in V22,V23,V26,V27 throughout all outer iterations.
#define START \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD m+24(FP),R3; MOVD k+32(FP),R4; MOVD rows+40(FP),R7; \
	VMOVI $3,V22.B16; VMOVI $9,V23.B16; VMOVI $27,V26.B16; VMOVI $82,V27.B16

// Four independent low-byte products. The right may be reused for
// all four groups. ZIP only clobbers temporaries V24 and V25.
#define STEP(op,d,v,q,b) \
	VMUL V22.B16,v.B16,V24.B16; VMUL V23.B16,v.B16,V25.B16; \
	op(d,q,b); op((d)+1,24,b); \
	VMUL V26.B16,v.B16,V24.B16; VMUL V27.B16,v.B16,v.B16; \
	op((d)+2,25,b); op((d)+3,24,b); op((d)+4,q,b)
#define BLOCK(op,d,ptr) \
	FLDPQ.P 32(ptr),(F20,F21); \
	STEP(op,d,V20,20,28); STEP(op,d,V21,21,29); \
	FLDPQ.P 32(ptr),(F20,F21); \
	STEP(op,d,V20,20,30); STEP(op,d,V21,21,31)

// MOVI V31.4S, #3. Use sums modulo 2^32 up to the final arithmetic
// shift. H times the five exact projections equals 256 times the trits.
#define THREE WORD $0x4f00047f
#define RECOVER(p,q,r,s,u) \
	VMUL V31.S4,p.S4,V20.S4; VMUL V31.S4,q.S4,V21.S4; VMUL V31.S4,r.S4,V28.S4; \
	VADD r.S4,p.S4,V24.S4; VSUB p.S4,u.S4,V25.S4; \
	VSUB q.S4,V20.S4,V20.S4; VSUB r.S4,V21.S4,V21.S4; VSUB s.S4,V28.S4,V28.S4; \
	VMLA V31.S4,u.S4,V24.S4; VMLS V31.S4,s.S4,V25.S4; \
	VSSHR $8,V20.S4,u.S4; VSSHR $8,V21.S4,s.S4; VSSHR $8,V28.S4,r.S4; \
	VSSHR $8,V24.S4,p.S4; VSSHR $8,V25.S4,q.S4

#define STREAM_ONE ·linear28One
#define STREAM_TWO ·linear28Two
#include "stream_five_body.h"

#define ROUTE_ONE ·routeLinearOne
#define ROUTE_TWO ·routeLinearTwo
#define ROUTE_START START
#define ROUTE_RIGHT1 RIGHT1
#define ROUTE_RIGHT2 RIGHT2
#define ROUTE_ALL(op) ALL(op)
#define ROUTE_BLOCK(op,d,ptr) BLOCK(op,d,ptr)
#define ROUTE_COEFF THREE
#define ROUTE_STEP $32
#define ROUTE_LOW(d,v) OUTLO(d,v)
#define ROUTE_HIGH(d,v) OUTHI(d,v)
#include "route28_body.h"
