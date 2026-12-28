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

#define STREAM_ONE ·stream87One
#define STREAM_TWO ·stream87Two
#include "stream_five_body.h"
