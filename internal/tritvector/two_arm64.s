//go:build arm64 && !purego

#include "textflag.h"

// The 16 B registers survive the whole multiplication. SMMLA needs
// columns 0 and 1 as adjacent eight-byte vectors, SDOT/SMLAL as full
// sixteen-byte vectors in separate registers.
#define RIGHT_PAIR(x,y) \
	VLD2.P 32(R2),[V0.B16,V1.B16]; \
	VZIP1 V1.D2,V0.D2,x.D2; VZIP2 V1.D2,V0.D2,y.D2
#define RIGHT_MM \
	RIGHT_PAIR(V16,V17); RIGHT_PAIR(V18,V19); RIGHT_PAIR(V20,V21); RIGHT_PAIR(V22,V23); \
	RIGHT_PAIR(V24,V25); RIGHT_PAIR(V26,V27); RIGHT_PAIR(V28,V29); RIGHT_PAIR(V30,V31)
#define RIGHT_COLS \
	VLD2.P 32(R2),[V16.B16,V17.B16]; VLD2.P 32(R2),[V18.B16,V19.B16]; \
	VLD2.P 32(R2),[V20.B16,V21.B16]; VLD2.P 32(R2),[V22.B16,V23.B16]; \
	VLD2.P 32(R2),[V24.B16,V25.B16]; VLD2.P 32(R2),[V26.B16,V27.B16]; \
	VLD2.P 32(R2),[V28.B16,V29.B16]; VLD2.P 32(R2),[V30.B16,V31.B16]
#define ZERO2 VMOVI $0,V0.B16; VMOVI $0,V1.B16
#define ZERO4 ZERO2; VMOVI $0,V2.B16; VMOVI $0,V3.B16
#define FIRST(x,d) VSSHR $6,x.B16,d.B16
#define NEXT(x,d,b) VSHL $b,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define SECOND(x,d) NEXT(x,d,2)
#define THIRD(x,d) NEXT(x,d,4)
#define FOURTH(x,d) NEXT(x,d,6)
#define LOWER(op) op(FIRST,16,17); op(SECOND,18,19); op(THIRD,20,21); op(FOURTH,22,23)
#define UPPER(op) op(FIRST,24,25); op(SECOND,26,27); op(THIRD,28,29); op(FOURTH,30,31)

// Each SMMLA yields both columns for both rows, in final output order.
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define MM8(f,x,y) \
	f(V4,V12); f(V6,V13); f(V8,V14); f(V10,V15); \
	MM(0,12,x); MM(1,13,x); MM(2,14,x); MM(3,15,x); \
	f(V5,V12); f(V7,V13); f(V9,V14); f(V11,V15); \
	MM(0,12,y); MM(1,13,y); MM(2,14,y); MM(3,15,y)
#define MM4(f,x,y) \
	f(V4,V12); f(V6,V13); f(V5,V14); f(V7,V15); \
	MM(0,12,x); MM(1,13,x); MM(0,14,y); MM(1,15,y)
#define MM2(f,x,y) f(V4,V12); f(V5,V13); MM(0,12,x); MM(1,13,y)

TEXT ·twoMM(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	RIGHT_MM
next:
	CMP $8,R3
	BLO tail
	ZERO4
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	FLDPQ 128(R1),(F8,F9)
	FLDPQ 192(R1),(F10,F11)
	LOWER(MM8)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	FLDPQ 160(R1),(F8,F9)
	FLDPQ 224(R1),(F10,F11)
	UPPER(MM8)
	VST1.P [V0.S4,V1.S4,V2.S4,V3.S4],64(R0)
	ADD $256,R1
	SUB $8,R3
	B next
tail:
	TBZ $2,R3,pair
	ZERO2
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	LOWER(MM4)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	UPPER(MM4)
	VST1.P [V0.S4,V1.S4],32(R0)
	ADD $128,R1
	SUB $4,R3
pair:
	CBZ R3,done
	ZERO2
	CMP $1,R3
	BEQ odd
	FLDPQ 0(R1),(F4,F5)
	LOWER(MM2)
	FLDPQ 32(R1),(F4,F5)
	UPPER(MM2)
	VADD V1.S4,V0.S4,V12.S4
	FMOVQ.P F12,16(R0)
	ADD $64,R1
	SUB $2,R3
	B pair
odd:
	FLDPD 0(R1),(F4,F5)
	LOWER(MM2)
	FLDPD 16(R1),(F4,F5)
	UPPER(MM2)
	VADD V1.S4,V0.S4,V12.S4
	FMOVD F12,(R0)
done:
	RET

// Two-column fallback keeps the same B and A layout for all rows.
#define ZIP_A \
	VLD1.P 32(R1),[V4.B16,V5.B16]; \
	VZIP1 V5.D2,V4.D2,V6.D2; VZIP2 V5.D2,V4.D2,V7.D2
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define DOT2(f,x,y) \
	f(V6,V12); f(V7,V13); DOT(0,12,x); DOT(1,12,y); DOT(2,13,x); DOT(3,13,y)
#define DOT1(f,x,y) f(V6,V12); DOT(0,12,x); DOT(1,12,y)

TEXT ·twoDot(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	RIGHT_COLS
next:
	CMP $1,R3
	BEQ odd
	ZERO4
	ZIP_A
	LOWER(DOT2)
	ZIP_A
	UPPER(DOT2)
	VADDP V1.S4,V0.S4,V12.S4
	VADDP V3.S4,V2.S4,V13.S4
	VADDP V13.S4,V12.S4,V12.S4
	FMOVQ.P F12,16(R0)
	SUBS $2,R3
	BNE next
	RET
odd:
	ZERO2
	FMOVQ.P 16(R1),F6
	LOWER(DOT1)
	FMOVQ (R1),F6
	UPPER(DOT1)
	VADDP V1.S4,V0.S4,V12.S4
	VADDP V12.S4,V12.S4,V12.S4
	FMOVD F12,(R0)
	RET

#define ACC(u,v,d) VSMLAL u.B8,v.B8,d.H8; VSMLAL2 u.B16,v.B16,d.H8
#define BOTH(f,x,y) \
	f(V6,V12); f(V7,V13); ACC(V12,x,V0); ACC(V12,y,V1); ACC(V13,x,V2); ACC(V13,y,V3)
#define SINGLE(f,x,y) f(V6,V12); ACC(V12,x,V0); ACC(V12,y,V1)
#define FIRST_HALF(op) \
	op(FIRST,V16,V17); op(SECOND,V18,V19); op(THIRD,V20,V21); op(FOURTH,V22,V23)
#define LAST_HALF(op) \
	op(FIRST,V24,V25); op(SECOND,V26,V27); op(THIRD,V28,V29); op(FOURTH,V30,V31)
#define FINISH \
	VADDP V13.H8,V12.H8,V12.H8; VADDP V12.H8,V12.H8,V12.H8; VSXTL V12.H4,V12.S4

TEXT ·twoNEON(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	RIGHT_COLS
next:
	CMP $1,R3
	BEQ odd
	ZERO4
	ZIP_A
	FIRST_HALF(BOTH)
	ZIP_A
	LAST_HALF(BOTH)
	VADDP V1.H8,V0.H8,V12.H8
	VADDP V3.H8,V2.H8,V13.H8
	FINISH
	FMOVQ.P F12,16(R0)
	SUBS $2,R3
	BNE next
	RET
odd:
	ZERO2
	FMOVQ.P 16(R1),F6
	FIRST_HALF(SINGLE)
	FMOVQ (R1),F6
	LAST_HALF(SINGLE)
	VADDP V1.H8,V0.H8,V12.H8
	VADDP V12.H8,V12.H8,V12.H8
	VADDP V12.H8,V12.H8,V12.H8
	VSXTL V12.H4,V12.S4
	FMOVD F12,(R0)
	RET
