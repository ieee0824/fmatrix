//go:build arm64 && !purego

#include "textflag.h"

// A complete block packs r,r+4,r+8,r+12 at the same K into a byte.
// An eight-row suffix instead packs r,r+2,r+4,r+6. The 64-bit lane of
// ST4 or ST2 is exactly the octet needed by either reader.
#define TILE(o,h,u) \
	FMOVQ o(R1),F0; FMOVQ (o+h)(R1),F1; FMOVQ (o+2*h)(R1),F2; FMOVQ (o+3*h)(R1),F3; \
	VABS V0.B16,V4.B16; VABS V1.B16,V5.B16; VABS V2.B16,V6.B16; VABS V3.B16,V7.B16; \
	VUMAX V4.B16,V28.B16,V28.B16; VUMAX V5.B16,V29.B16,V29.B16; \
	VUMAX V6.B16,V30.B16,V30.B16; VUMAX V7.B16,V31.B16,V31.B16; \
	VADD V27.B16,V0.B16,u.B16; VADD V27.B16,V1.B16,V1.B16; VADD V27.B16,V2.B16,V2.B16; \
	VSLI $2,V1.B16,u.B16; VSLI $4,V2.B16,u.B16; VSLI $6,V3.B16,u.B16

TEXT ·packNEON(SB),NOSPLIT,$0-25
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD m+16(FP),R2
	VMOVI $1,V27.B16
	VMOVI $0,V28.B16
	VMOVI $0,V29.B16
	VMOVI $0,V30.B16
	VMOVI $0,V31.B16
next:
	CMP $16,R2
	BLO short
	MOVD $8,R3
block:
	TILE(0,512,V8)
	TILE(128,512,V9)
	TILE(256,512,V10)
	TILE(384,512,V11)
	VST4.P [V8.D2,V9.D2,V10.D2,V11.D2],64(R0)
	ADD $16,R1
	SUBS $1,R3
	BNE block
	ADD $1920,R1
	SUB $16,R2
	B next
short:
	CBZ R2,valid
	MOVD $8,R3
tail:
	TILE(0,256,V8)
	TILE(128,256,V9)
	VST2.P [V8.D2,V9.D2],32(R0)
	ADD $16,R1
	SUBS $1,R3
	BNE tail
valid:
	VUMAX V29.B16,V28.B16,V28.B16
	VUMAX V31.B16,V30.B16,V30.B16
	VUMAX V30.B16,V28.B16,V28.B16
	VCMHI V27.B16,V28.B16,V28.B16
	VADDV V28.B16,V28
	VMOV V28.B[0],R3
	CMP $0,R3
	CSET EQ,R3
	MOVB R3,ret+24(FP)
	RET

// All 16 right vectors remain in V16..V31. A single-column reader has
// two identical right halves. The two-column reader occupies each half
// with a different column of the right matrix.
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define DUP_B \
	VLD4R.P 32(R2),[V16.D2,V17.D2,V18.D2,V19.D2]; \
	VLD4R.P 32(R2),[V20.D2,V21.D2,V22.D2,V23.D2]; \
	VLD4R.P 32(R2),[V24.D2,V25.D2,V26.D2,V27.D2]; \
	VLD4R.P 32(R2),[V28.D2,V29.D2,V30.D2,V31.D2]
#define COLS(x,y) \
	VLD2.P 32(R2),[V0.B16,V1.B16]; \
	VZIP1 V1.D2,V0.D2,x.D2; VZIP2 V1.D2,V0.D2,y.D2
#define PAIR_B \
	COLS(V16,V17); COLS(V18,V19); COLS(V20,V21); COLS(V22,V23); \
	COLS(V24,V25); COLS(V26,V27); COLS(V28,V29); COLS(V30,V31)

// Compute the negative right sums with signed -1 as a multiplier.
// Neither reader ever negates an int8 value.
#define BIAS(op) \
	VMOVI $255,V15.B16; VMOVI $0,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16; VMOVI $0,V3.B16; \
	op(0,15,16); op(1,15,17); op(2,15,18); op(3,15,19); \
	op(0,15,20); op(1,15,21); op(2,15,22); op(3,15,23); \
	op(0,15,24); op(1,15,25); op(2,15,26); op(3,15,27); \
	op(0,15,28); op(1,15,29); op(2,15,30); op(3,15,31); \
	VADD V1.S4,V0.S4,V0.S4; VADD V3.S4,V2.S4,V2.S4; VADD V2.S4,V0.S4,V0.S4
#define BIAS_SCALE \
	VSHL $2,V0.S4,V1.S4; VSHL $4,V0.S4,V2.S4; \
	VADD V1.S4,V0.S4,V0.S4; VADD V2.S4,V0.S4,V0.S4; \
	VMOVI $12,V10.B16; VMOVI $48,V11.B16; VMOVI $192,V12.B16
#define INIT \
	VDUP R4,V0.D2; VDUP R5,V2.D2; VDUP R6,V4.D2; VMOVI $0,V6.B16
#define TWICE \
	INIT; VMOV V0.B16,V1.B16; VMOV V2.B16,V3.B16; VMOV V4.B16,V5.B16; VMOVI $0,V7.B16
#define ONCE \
	INIT; VMOVI $0,V1.B16; VMOVI $0,V3.B16; VMOVI $0,V5.B16; VMOVI $0,V7.B16

// The raw P term includes the other three fields multiplied by the
// same right octet. Keep all four sums until the end of K.
#define MASK(x) VAND V10.B16,x.B16,V13.B16; VAND V11.B16,x.B16,V14.B16; VAND V12.B16,x.B16,V15.B16
#define UPDATE(op,off,x,y) \
	FLDPQ off(R1),(F8,F9); \
	MASK(V8); op(0,8,x); op(2,13,x); op(4,14,x); op(6,15,x); \
	MASK(V9); op(1,9,y); op(3,13,y); op(5,14,y); op(7,15,y)
#define BODY(op) \
	UPDATE(op,0,16,16); UPDATE(op,32,17,17); UPDATE(op,64,18,18); UPDATE(op,96,19,19); \
	UPDATE(op,128,20,20); UPDATE(op,160,21,21); UPDATE(op,192,22,22); UPDATE(op,224,23,23); \
	UPDATE(op,256,24,24); UPDATE(op,288,25,25); UPDATE(op,320,26,26); UPDATE(op,352,27,27); \
	UPDATE(op,384,28,28); UPDATE(op,416,29,29); UPDATE(op,448,30,30); UPDATE(op,480,31,31)
#define HALF(op) \
	UPDATE(op,0,16,17); UPDATE(op,32,18,19); UPDATE(op,64,20,21); UPDATE(op,96,22,23); \
	UPDATE(op,128,24,25); UPDATE(op,160,26,27); UPDATE(op,192,28,29); UPDATE(op,224,30,31); \
	VADD V1.S4,V0.S4,V0.S4; VADD V3.S4,V2.S4,V2.S4; \
	VADD V5.S4,V4.S4,V4.S4; VADD V7.S4,V6.S4,V6.S4
#define FINISH(a,b,c,d) \
	VADD b.S4,c.S4,V8.S4; VSUB d.S4,a.S4,a.S4; VSSHR $2,b.S4,b.S4; \
	VSSHR $4,c.S4,c.S4; VSSHR $6,d.S4,d.S4; VSUB V8.S4,a.S4,a.S4

TEXT ·dotOne(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	DUP_B
	BIAS(DOT)
	VADDP V0.S4,V0.S4,V0.S4
	BIAS_SCALE
	// Zero high halves: each bias is added to exactly one partial.
	VMOV V0.S[0],R4
	VMOV V1.S[0],R5
	VMOV V2.S[0],R6
next:
	CMP $16,R3
	BLO short
	TWICE
	BODY(DOT)
	VADDP V1.S4,V0.S4,V0.S4
	VADDP V3.S4,V2.S4,V1.S4
	VADDP V5.S4,V4.S4,V2.S4
	VADDP V7.S4,V6.S4,V3.S4
	FINISH(V0,V1,V2,V3)
	VST1.P [V0.S4,V1.S4,V2.S4,V3.S4],64(R0)
	ADD $512,R1
	SUB $16,R3
	B next
short:
	CBZ R3,done
	ONCE
	HALF(DOT)
	FINISH(V0,V2,V4,V6)
	VADDP V2.S4,V0.S4,V0.S4
	VADDP V6.S4,V4.S4,V1.S4
	VST1.P [V0.S4,V1.S4],32(R0)
done:
	RET

TEXT ·mmTwo(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	PAIR_B
	BIAS(MM)
	BIAS_SCALE
	VMOV V0.D[0],R4
	VMOV V1.D[0],R5
	VMOV V2.D[0],R6
next:
	CMP $16,R3
	BLO short
	TWICE
	BODY(MM)
	FINISH(V0,V2,V4,V6)
	FINISH(V1,V3,V5,V7)
	VST1.P [V0.S4,V1.S4,V2.S4,V3.S4],64(R0)
	VST1.P [V4.S4,V5.S4,V6.S4,V7.S4],64(R0)
	ADD $512,R1
	SUB $16,R3
	B next
short:
	CBZ R3,done
	ONCE
	HALF(MM)
	FINISH(V0,V2,V4,V6)
	FSTPQ (F0,F2),(R0)
	FSTPQ (F4,F6),32(R0)
done:
	RET
