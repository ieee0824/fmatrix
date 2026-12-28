//go:build arm64 && !purego

#include "textflag.h"

// An A vector consists of two rows of eight compressed bytes. Replicate
// each B octet in both halves and keep all of B resident across all rows.
#define RIGHT \
	VLD4R.P 32(R2),[V16.D2,V17.D2,V18.D2,V19.D2]; \
	VLD4R.P 32(R2),[V20.D2,V21.D2,V22.D2,V23.D2]; \
	VLD4R.P 32(R2),[V24.D2,V25.D2,V26.D2,V27.D2]; \
	VLD4R.P 32(R2),[V28.D2,V29.D2,V30.D2,V31.D2]
#define ZERO2 VMOVI $0,V0.B16; VMOVI $0,V1.B16
#define ZERO4 ZERO2; VMOVI $0,V2.B16; VMOVI $0,V3.B16
#define FIRST(x,d) VSSHR $6,x.B16,d.B16
#define NEXT(x,d,b) VSHL $b,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define SECOND(x,d) NEXT(x,d,2)
#define THIRD(x,d) NEXT(x,d,4)
#define FOURTH(x,d) NEXT(x,d,6)
#define LOWER(op) op(FIRST,16,17); op(SECOND,18,19); op(THIRD,20,21); op(FOURTH,22,23)
#define UPPER(op) op(FIRST,24,25); op(SECOND,26,27); op(THIRD,28,29); op(FOURTH,30,31)
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define DOT8(f,x,y) \
	f(V4,V12); f(V6,V13); f(V8,V14); f(V10,V15); \
	DOT(0,12,x); DOT(1,13,x); DOT(2,14,x); DOT(3,15,x); \
	f(V5,V12); f(V7,V13); f(V9,V14); f(V11,V15); \
	DOT(0,12,y); DOT(1,13,y); DOT(2,14,y); DOT(3,15,y)
#define DOT4(f,x,y) \
	f(V4,V12); f(V6,V13); f(V5,V14); f(V7,V15); \
	DOT(0,12,x); DOT(1,13,x); DOT(0,14,y); DOT(1,15,y)
#define DOT2(f,x,y) \
	f(V4,V12); f(V5,V13); DOT(0,12,x); DOT(1,13,y)

TEXT ·oneDot(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	CMP $1,R3
	BEQ single
	RIGHT
next:
	CMP $8,R3
	BLO tail
	ZERO4
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	FLDPQ 128(R1),(F8,F9)
	FLDPQ 192(R1),(F10,F11)
	LOWER(DOT8)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	FLDPQ 160(R1),(F8,F9)
	FLDPQ 224(R1),(F10,F11)
	UPPER(DOT8)
	VADDP V1.S4,V0.S4,V12.S4
	VADDP V3.S4,V2.S4,V13.S4
	VST1.P [V12.S4,V13.S4],32(R0)
	ADD $256,R1
	SUB $8,R3
	B next
tail:
	TBZ $2,R3,pair
	ZERO2
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	LOWER(DOT4)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	UPPER(DOT4)
	VADDP V1.S4,V0.S4,V12.S4
	FMOVQ.P F12,16(R0)
	ADD $128,R1
	SUB $4,R3
pair:
	CBZ R3,done
	ZERO2
	CMP $1,R3
	BEQ odd
	FLDPQ 0(R1),(F4,F5)
	LOWER(DOT2)
	FLDPQ 32(R1),(F4,F5)
	UPPER(DOT2)
	VADD V1.S4,V0.S4,V12.S4
	VADDP V12.S4,V12.S4,V12.S4
	FMOVD.P F12,8(R0)
	ADD $64,R1
	SUB $2,R3
	B pair
odd:
	// An odd tail has no padding. Each D load zeroes the upper half.
	FLDPD 0(R1),(F4,F5)
	LOWER(DOT2)
	FLDPD 16(R1),(F4,F5)
	UPPER(DOT2)
	VADD V1.S4,V0.S4,V12.S4
	VADDP V12.S4,V12.S4,V12.S4
	FMOVS F12,(R0)
done:
	RET
single:
	// m == 1. No interleaving, both operands already have row order.
	VLD1.P 64(R2),[V16.B16,V17.B16,V18.B16,V19.B16]
	VLD1 (R2),[V20.B16,V21.B16,V22.B16,V23.B16]
	ZERO2
	FLDPQ (R1),(F4,F5)
	DOT2(FIRST,16,20)
	DOT2(SECOND,17,21)
	DOT2(THIRD,18,22)
	DOT2(FOURTH,19,23)
	VADD V1.S4,V0.S4,V12.S4
	VADDV V12.S4,V12
	FMOVS F12,(R0)
	RET

// On plain ASIMD the two halves accumulate into separate 16-bit rows.
// At most 16 products contribute to a lane before horizontal reduction.
#define ACC(x,y,d,e) VSMLAL x.B8,y.B8,d.H8; VSMLAL2 x.B16,y.B16,e.H8
#define WIDE(f,x,y) \
	f(V4,V12); f(V5,V13); ACC(V12,x,V0,V1); ACC(V13,y,V0,V1)
#define WLOW \
	WIDE(FIRST,V16,V17); WIDE(SECOND,V18,V19); WIDE(THIRD,V20,V21); WIDE(FOURTH,V22,V23)
#define WHIGH \
	WIDE(FIRST,V24,V25); WIDE(SECOND,V26,V27); WIDE(THIRD,V28,V29); WIDE(FOURTH,V30,V31)
#define REDUCE \
	VADDP V1.H8,V0.H8,V12.H8; VADDP V12.H8,V12.H8,V12.H8; \
	VADDP V12.H8,V12.H8,V12.H8; VSXTL V12.H4,V12.S4

TEXT ·oneNEON(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	RIGHT
next:
	ZERO2
	CMP $1,R3
	BEQ odd
	FLDPQ 0(R1),(F4,F5)
	WLOW
	FLDPQ 32(R1),(F4,F5)
	WHIGH
	REDUCE
	FMOVD.P F12,8(R0)
	ADD $64,R1
	SUBS $2,R3
	BNE next
	RET
odd:
	FLDPD 0(R1),(F4,F5)
	WLOW
	FLDPD 16(R1),(F4,F5)
	WHIGH
	REDUCE
	FMOVS F12,(R0)
	RET
