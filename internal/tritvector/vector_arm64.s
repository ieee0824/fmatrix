//go:build arm64 && !purego

#include "textflag.h"

// Each lane holds four independent two-bit two's complement fields.
// ABS(-128) is 0x80 and fails the unsigned test, as intended.
#define CHECK(a,b,c,d) \
	VABS a.B16,V8.B16; VABS b.B16,V9.B16; VABS c.B16,V10.B16; VABS d.B16,V11.B16; \
	VUMAX V8.B16,V12.B16,V12.B16; VUMAX V9.B16,V13.B16,V13.B16; \
	VUMAX V10.B16,V14.B16,V14.B16; VUMAX V11.B16,V15.B16,V15.B16
#define COMPRESS(a,b,c,d) \
	VSLI $2,c.B16,d.B16; VSLI $4,b.B16,d.B16; VSLI $6,a.B16,d.B16
#define PAIR64 \
	VLD1.P 64(R1),[V0.B16,V1.B16,V2.B16,V3.B16]; \
	VLD1.P 64(R3),[V4.B16,V5.B16,V6.B16,V7.B16]; \
	CHECK(V0,V1,V2,V3); CHECK(V4,V5,V6,V7); \
	COMPRESS(V0,V1,V2,V3); COMPRESS(V4,V5,V6,V7); \
	VZIP1 V7.D2,V3.D2,V16.D2; VZIP2 V7.D2,V3.D2,V17.D2; \
	VST1.P [V16.B16,V17.B16],32(R0)
#define ODD64 \
	VLD1.P 64(R1),[V0.B16,V1.B16,V2.B16,V3.B16]; \
	CHECK(V0,V1,V2,V3); COMPRESS(V0,V1,V2,V3); FMOVQ.P F3,16(R0)

TEXT ·packNEON(SB),NOSPLIT,$0-25
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD m+16(FP),R2
	VMOVI $0,V12.B16
	VMOVI $0,V13.B16
	VMOVI $0,V14.B16
	VMOVI $0,V15.B16
packCheck:
	CMP $2,R2
	BLO packTail
	ADD $128,R1,R3
	PAIR64
	PAIR64
	MOVD R3,R1
	SUB $2,R2
	B packCheck
packTail:
	CBZ R2,packTest
	ODD64
	ODD64
packTest:
	VUMAX V13.B16,V12.B16,V12.B16
	VUMAX V15.B16,V14.B16,V14.B16
	VUMAX V14.B16,V12.B16,V12.B16
	VMOVI $1,V0.B16
	VCMHI V0.B16,V12.B16,V12.B16
	// Up to 16 lanes are 0xff. Their sum mod 256 vanishes iff all are 0.
	VADDV V12.B16,V12
	VMOV V12.B[0],R3
	CMP $0,R3
	CSET EQ,R3
	MOVB R3,ret+24(FP)
	RET

#define ZEROS \
	VMOVI $0,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16; VMOVI $0,V3.B16; \
	VMOVI $0,V4.B16; VMOVI $0,V5.B16; VMOVI $0,V6.B16; VMOVI $0,V7.B16
#define FIRST(src,dst) VSSHR $6,src.B16,dst.B16
#define FIELD(src,dst,n) VSHL $n,src.B16,dst.B16; VSSHR $6,dst.B16,dst.B16
#define SECOND(src,dst) FIELD(src,dst,2)
#define THIRD(src,dst) FIELD(src,dst,4)
#define FOURTH(src,dst) FIELD(src,dst,6)
#define BLOAD VLD4.P 64(R2),[V16.B16,V17.B16,V18.B16,V19.B16]

// FEAT_I8MM. Right rows 0..7 and 8..15 become two pairs of columns
// each. SMMLA Vd.4S,Vn.16B,Vm.16B multiplies 2x8 and 8x2.
#define BZIP \
	BLOAD; \
	VZIP1 V17.D2,V16.D2,V20.D2; VZIP1 V19.D2,V18.D2,V21.D2; \
	VZIP2 V17.D2,V16.D2,V22.D2; VZIP2 V19.D2,V18.D2,V23.D2
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define MM8(f) \
	BZIP; \
	f(V8,V24); f(V10,V26); f(V12,V28); f(V14,V30); \
	MM(0,24,20); MM(1,24,21); MM(2,26,20); MM(3,26,21); \
	MM(4,28,20); MM(5,28,21); MM(6,30,20); MM(7,30,21); \
	f(V9,V25); f(V11,V27); f(V13,V29); f(V15,V31); \
	MM(0,25,22); MM(1,25,23); MM(2,27,22); MM(3,27,23); \
	MM(4,29,22); MM(5,29,23); MM(6,31,22); MM(7,31,23)
#define MM4(f) \
	BZIP; f(V8,V24); f(V10,V26); f(V9,V25); f(V11,V27); \
	MM(0,24,20); MM(1,24,21); MM(2,26,20); MM(3,26,21); \
	MM(0,25,22); MM(1,25,23); MM(2,27,22); MM(3,27,23)
#define MM2(f) \
	BZIP; f(V8,V24); f(V9,V25); \
	MM(0,24,20); MM(1,24,21); MM(0,25,22); MM(1,25,23)
#define EMIT(x,y) \
	VZIP1 y.D2,x.D2,V24.D2; VZIP2 y.D2,x.D2,V25.D2; \
	VST1.P [V24.S4,V25.S4],32(R0)

TEXT ·mulI8MM(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
mmNext:
	CMP $8,R3
	BLO mmTail
	ZEROS
	MOVD $2,R4
mmHalf:
	FLDPQ 0(R1),(F8,F9)
	FLDPQ 64(R1),(F10,F11)
	FLDPQ 128(R1),(F12,F13)
	FLDPQ 192(R1),(F14,F15)
	MM8(FIRST)
	MM8(SECOND)
	MM8(THIRD)
	MM8(FOURTH)
	ADD $32,R1
	SUBS $1,R4
	BNE mmHalf
	ADD $192,R1
	SUB $512,R2
	EMIT(V0,V1)
	EMIT(V2,V3)
	EMIT(V4,V5)
	EMIT(V6,V7)
	SUB $8,R3
	B mmNext
mmTail:
	CMP $4,R3
	BLO mmPairs
	VMOVI $0,V0.B16
	VMOVI $0,V1.B16
	VMOVI $0,V2.B16
	VMOVI $0,V3.B16
	MOVD $2,R4
mmHalfFour:
	FLDPQ 0(R1),(F8,F9)
	FLDPQ 64(R1),(F10,F11)
	MM4(FIRST)
	MM4(SECOND)
	MM4(THIRD)
	MM4(FOURTH)
	ADD $32,R1
	SUBS $1,R4
	BNE mmHalfFour
	ADD $64,R1
	SUB $512,R2
	EMIT(V0,V1)
	EMIT(V2,V3)
	SUB $4,R3
mmPairs:
	CBZ R3,mmDone
	VMOVI $0,V0.B16
	VMOVI $0,V1.B16
	MOVD $2,R4
mmShort:
	CMP $1,R3
	BEQ mmOdd
	VLD1.P 32(R1),[V8.B16,V9.B16]
	B mmWork
mmOdd:
	// Scalar D loads clear the high half. Do not read a padded row.
	FMOVD.P 8(R1),F8
	FMOVD.P 8(R1),F9
mmWork:
	MM2(FIRST)
	MM2(SECOND)
	MM2(THIRD)
	MM2(FOURTH)
	SUBS $1,R4
	BNE mmShort
	SUB $512,R2
	VZIP1 V1.D2,V0.D2,V24.D2
	FMOVQ.P F24,16(R0)
	CMP $1,R3
	BEQ mmDone
	VZIP2 V1.D2,V0.D2,V24.D2
	FMOVQ.P F24,16(R0)
	SUB $2,R3
	B mmPairs
mmDone:
	RET

// The two alternative readers recover full 16-column rows by zipping
// packed halves once, before expanding four successive bit fields.
#define TRANSPOSE \
	VLD1.P 32(R1),[V8.B16,V9.B16]; \
	VZIP1 V9.D2,V8.D2,V10.D2; VZIP2 V9.D2,V8.D2,V11.D2
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define DOTROW(f) \
	BLOAD; f(V10,V12); f(V11,V13); \
	DOT(0,12,16); DOT(1,12,17); DOT(2,12,18); DOT(3,12,19); \
	DOT(4,13,16); DOT(5,13,17); DOT(6,13,18); DOT(7,13,19)
#define DOTONE(f) \
	BLOAD; f(V10,V12); DOT(0,12,16); DOT(1,12,17); DOT(2,12,18); DOT(3,12,19)
#define HADD(a,b,c,d) \
	VADDP b.S4,a.S4,V8.S4; VADDP d.S4,c.S4,V9.S4; \
	VADDP V9.S4,V8.S4,V8.S4; FMOVQ.P F8,16(R0)
#define MLA(a,b,d) VSMLAL a.B8,b.B8,d.H8; VSMLAL2 a.B16,b.B16,d.H8
#define WIDEROW(f) \
	BLOAD; f(V10,V12); f(V11,V13); \
	MLA(V12,V16,V0); MLA(V12,V17,V1); MLA(V12,V18,V2); MLA(V12,V19,V3); \
	MLA(V13,V16,V4); MLA(V13,V17,V5); MLA(V13,V18,V6); MLA(V13,V19,V7)
#define SUM16(a,b,c,d) \
	VADDP b.H8,a.H8,V8.H8; VADDP d.H8,c.H8,V9.H8; \
	VADDP V9.H8,V8.H8,V8.H8; VADDP V8.H8,V8.H8,V8.H8; \
	VSXTL V8.H4,V8.S4; FMOVQ.P F8,16(R0)
#define ROWPAIR(op,emit) \
next: \
	ZEROS; MOVD $2,R4; \
half: \
	CMP $1,R3; BEQ single; TRANSPOSE; B work; \
single: \
	FMOVQ.P 16(R1),F10; VMOVI $0,V11.B16; \
work: \
	op(FIRST); op(SECOND); op(THIRD); op(FOURTH); \
	SUBS $1,R4; BNE half; SUB $512,R2; \
	emit(V0,V1,V2,V3); CMP $1,R3; BEQ done; \
	emit(V4,V5,V6,V7); SUBS $2,R3; BNE next; \
done: \
	RET

TEXT ·mulDot(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	CMP $1,R3
	BEQ dotOne
	ROWPAIR(DOTROW,HADD)
dotOne:
	// One true row has contiguous 16-column chunks. No pair to zip.
	VMOVI $0,V0.B16
	VMOVI $0,V1.B16
	VMOVI $0,V2.B16
	VMOVI $0,V3.B16
	MOVD $2,R4
dotOneHalf:
	FMOVQ.P 16(R1),F10
	DOTONE(FIRST)
	DOTONE(SECOND)
	DOTONE(THIRD)
	DOTONE(FOURTH)
	SUBS $1,R4
	BNE dotOneHalf
	HADD(V0,V1,V2,V3)
	RET

TEXT ·mulNEON(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	ROWPAIR(WIDEROW,SUM16)
