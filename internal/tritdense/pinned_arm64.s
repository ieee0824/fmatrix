//go:build !purego

#include "textflag.h"

// Sixteen duplicated right octets live in V16..V31. Two groups of four
// independent accumulators cover a full strip without an inner branch.
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define CLEAR4(a,b,c,d) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define EIGHT(x,y) \
	VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]; \
	VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]; \
	DOT(0,8,x); DOT(1,9,x); DOT(2,10,x); DOT(3,11,x); \
	DOT(4,12,y); DOT(5,13,y); DOT(6,14,y); DOT(7,15,y)
#define FOUR(a,b,x,y) \
	FLDPQ a(R1),(F8,F9); FLDPQ b(R1),(F10,F11); \
	DOT(0,8,x); DOT(1,9,x); DOT(2,10,y); DOT(3,11,y)
#define TWO(a,b,c,d,w,x,y,z) \
	FMOVQ a(R1),F8; FMOVQ b(R1),F9; FMOVQ c(R1),F10; FMOVQ d(R1),F11; \
	DOT(0,8,w); DOT(1,9,x); DOT(2,10,y); DOT(3,11,z)

TEXT ·dot128(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	VLD4R.P 32(R2),[V16.D2,V17.D2,V18.D2,V19.D2]
	VLD4R.P 32(R2),[V20.D2,V21.D2,V22.D2,V23.D2]
	VLD4R.P 32(R2),[V24.D2,V25.D2,V26.D2,V27.D2]
	VLD4R.P 32(R2),[V28.D2,V29.D2,V30.D2,V31.D2]
	CMP $4,R3
	BLS small
row:
	CLEAR4(V0,V1,V2,V3)
	CLEAR4(V4,V5,V6,V7)
	EIGHT(16,17)
	EIGHT(18,19)
	EIGHT(20,21)
	EIGHT(22,23)
	EIGHT(24,25)
	EIGHT(26,27)
	EIGHT(28,29)
	EIGHT(30,31)
	VADD V4.S4,V0.S4,V0.S4
	VADD V5.S4,V1.S4,V1.S4
	VADD V6.S4,V2.S4,V2.S4
	VADD V7.S4,V3.S4,V3.S4
	VADDP V1.S4,V0.S4,V8.S4
	VADDP V3.S4,V2.S4,V9.S4
	SUBS $8,R3
	BLO lastWide
	VST1.P [V8.S4,V9.S4],32(R0)
	CMP $4,R3
	BHI row
	CBZ R3,done
small:
	CLEAR4(V0,V1,V2,V3)
	CMP $2,R3
	BLS pair
	FOUR(0,64,16,17)
	FOUR(128,192,18,19)
	FOUR(256,320,20,21)
	FOUR(384,448,22,23)
	FOUR(512,576,24,25)
	FOUR(640,704,26,27)
	FOUR(768,832,28,29)
	FOUR(896,960,30,31)
	VADD V2.S4,V0.S4,V0.S4
	VADD V3.S4,V1.S4,V1.S4
	VADDP V1.S4,V0.S4,V9.S4
	TBNZ $0,R3,three
	FMOVQ F9,(R0)
	RET
pair:
	TWO(0,64,128,192,16,17,18,19)
	TWO(256,320,384,448,20,21,22,23)
	TWO(512,576,640,704,24,25,26,27)
	TWO(768,832,896,960,28,29,30,31)
	VADD V2.S4,V0.S4,V0.S4
	VADD V3.S4,V1.S4,V1.S4
	VADD V1.S4,V0.S4,V0.S4
	VADDP V0.S4,V0.S4,V9.S4
	TBNZ $0,R3,one
	FMOVD F9,(R0)
	RET
lastWide:
	// Remaining counts 5,6,7 minus 8 retain the low two bits.
	FMOVQ.P F8,16(R0)
	TBZ $1,R3,one
three:
	FMOVD.P F9,8(R0)
	TBZ $0,R3,done
	VST1 V9.S[2],(R0)
done:
	RET
one:
	FMOVS F9,(R0)
	RET
