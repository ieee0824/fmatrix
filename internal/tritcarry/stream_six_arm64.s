//go:build arm64 && !purego

#include "textflag.h"

// V0..V17 hold six projections for each of three ten-row blocks.
// V18..V21 are left octets, V22..V25 their shared right. VMUL writes
// the low byte to V26. The five constants are independent of the right.
#define INIT \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD triples+24(FP),R3; MOVD singles+32(FP),R4; MOVD k+40(FP),R5; \
	VMOVI $3,V27.B16; VMOVI $9,V28.B16; VMOVI $27,V29.B16; \
	VMOVI $81,V30.B16; VMOVI $243,V31.B16
#define ZERO6(a,b,c,d,e,f) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,d.B16; VMOVI $0,e.B16; VMOVI $0,f.B16
#define RESET MOVD R2,R6; MOVD R5,R7; ZERO6(V0,V1,V2,V3,V4,V5)
#define RESET3 \
	ADD R5<<1,R1,R8; ADD R5<<2,R1,R9; RESET; \
	ZERO6(V6,V7,V8,V9,V10,V11); ZERO6(V12,V13,V14,V15,V16,V17)
#define DOT(d,x,b) WORD $(0x4e809400+((b)<<16)+((x)<<5)+(d))
#define MAT(d,x,b) WORD $(0x4e80a400+((b)<<16)+((x)<<5)+(d))
#define SIX(op,d,x,v,b) \
	op(d,x,b); \
	VMUL V27.B16,v.B16,V26.B16; op(d+1,26,b); \
	VMUL V28.B16,v.B16,V26.B16; op(d+2,26,b); \
	VMUL V29.B16,v.B16,V26.B16; op(d+3,26,b); \
	VMUL V30.B16,v.B16,V26.B16; op(d+4,26,b); \
	VMUL V31.B16,v.B16,V26.B16; op(d+5,26,b)
#define BLOCK(op,d,r) \
	VLD1.P 64(r),[V18.B16,V19.B16,V20.B16,V21.B16]; \
	SIX(op,d,18,V18,22); SIX(op,d,19,V19,23); \
	SIX(op,d,20,V20,24); SIX(op,d,21,V21,25)
#define RIGHT1 VLD4R.P 32(R6),[V22.D2,V23.D2,V24.D2,V25.D2]
#define RIGHT2 \
	VLD2.P 32(R6),[V18.B16,V19.B16]; VLD2.P 32(R6),[V20.B16,V21.B16]; \
	VZIP1 V19.D2,V18.D2,V22.D2; VZIP2 V19.D2,V18.D2,V23.D2; \
	VZIP1 V21.D2,V20.D2,V24.D2; VZIP2 V21.D2,V20.D2,V25.D2

// MOVI V26.4S,#3. Recover U[j+1] - 3U[j] in descending order and
// shift only after the numerator has returned to the signed range.
#define THREE WORD $0x4f00047a
#define RECOVER(a,b,c,d,e,f) \
	VMLS V26.S4,e.S4,f.S4; VMLS V26.S4,d.S4,e.S4; \
	VMLS V26.S4,c.S4,d.S4; VMLS V26.S4,b.S4,c.S4; VMLS V26.S4,a.S4,b.S4; \
	VSSHR $8,f.S4,f.S4; VSSHR $8,e.S4,e.S4; VSSHR $8,d.S4,d.S4; \
	VSSHR $8,c.S4,c.S4; VSSHR $8,b.S4,b.S4
#define STORE2(a,b,c,d,e) \
	VST1.P [a.S4,b.S4,c.S4,d.S4],64(R0); VST1.P [e.S4],16(R0)

// Each SDOT accumulator holds two partials for the even row and two
// for the odd row. Pairwise add two blocks for the same exponent,
// yielding [even0,odd0,even1,odd1]. ST4 of D[0] then D[1] gathers the
// first eight rows of each block, with ST1 for its final two rows.
#define DOT20 \
	VADDP V6.S4,V0.S4,V0.S4; VADDP V7.S4,V1.S4,V1.S4; \
	VADDP V8.S4,V2.S4,V2.S4; VADDP V9.S4,V3.S4,V3.S4; \
	VADDP V10.S4,V4.S4,V4.S4; VADDP V11.S4,V5.S4,V5.S4; \
	RECOVER(V0,V1,V2,V3,V4,V5); \
	WORD $0x0dbfa401; VST1.P V5.D[0],8(R0); \
	WORD $0x4dbfa401; VST1.P V5.D[1],8(R0)
// One block: combine adjacent exponents before the three MLS.
#define DOT10(a,b,c,d,e,f) \
	VADDP b.S4,a.S4,V18.S4; VADDP d.S4,c.S4,V19.S4; VADDP f.S4,e.S4,V20.S4; \
	VEXT $8,V19.B16,V18.B16,V21.B16; VEXT $8,V20.B16,V19.B16,V22.B16; \
	VEXT $8,V20.B16,V20.B16,V23.B16; \
	VMLS V26.S4,V18.S4,V21.S4; VMLS V26.S4,V19.S4,V22.S4; VMLS V26.S4,V20.S4,V23.S4; \
	VSSHR $8,V21.S4,V21.S4; VSSHR $8,V22.S4,V22.S4; VSSHR $8,V23.S4,V23.S4; \
	VST1.P [V21.S4,V22.S4],32(R0); FMOVD.P F23,8(R0)

TEXT ·sixStreamDot(SB),NOSPLIT,$0-48
	INIT
	CBZ R3,tail1
rows30dot:
	RESET3
inner30dot:
	RIGHT1
	BLOCK(DOT,0,R1)
	BLOCK(DOT,6,R8)
	BLOCK(DOT,12,R9)
	SUBS $32,R7
	BNE inner30dot
	THREE
	DOT20
	DOT10(V12,V13,V14,V15,V16,V17)
	MOVD R9,R1
	SUBS $1,R3
	BNE rows30dot
tail1:
	CBZ R4,done1
rows10dot:
	RESET
inner10dot:
	RIGHT1
	BLOCK(DOT,0,R1)
	SUBS $32,R7
	BNE inner10dot
	THREE
	DOT10(V0,V1,V2,V3,V4,V5)
	SUBS $1,R4
	BNE rows10dot
done1:
	RET

TEXT ·sixStreamMM(SB),NOSPLIT,$0-48
	INIT
	CBZ R3,tail2
rows30mm:
	RESET3
inner30mm:
	RIGHT2
	BLOCK(MAT,0,R1)
	BLOCK(MAT,6,R8)
	BLOCK(MAT,12,R9)
	SUBS $32,R7
	BNE inner30mm
	THREE
	RECOVER(V0,V1,V2,V3,V4,V5)
	STORE2(V1,V2,V3,V4,V5)
	RECOVER(V6,V7,V8,V9,V10,V11)
	STORE2(V7,V8,V9,V10,V11)
	RECOVER(V12,V13,V14,V15,V16,V17)
	STORE2(V13,V14,V15,V16,V17)
	MOVD R9,R1
	SUBS $1,R3
	BNE rows30mm
tail2:
	CBZ R4,done2
rows10mm:
	RESET
inner10mm:
	RIGHT2
	BLOCK(MAT,0,R1)
	SUBS $32,R7
	BNE inner10mm
	THREE
	RECOVER(V0,V1,V2,V3,V4,V5)
	STORE2(V1,V2,V3,V4,V5)
	SUBS $1,R4
	BNE rows10mm
done2:
	RET
