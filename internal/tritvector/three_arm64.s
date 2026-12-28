//go:build !purego

#include "textflag.h"

#define ENTRY \
	MOVD dst+0(FP),R0; MOVD data+8(FP),R1; MOVD b+16(FP),R2; MOVD m+24(FP),R3
#define ZERO3 VMOVI $0,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16
#define ZERO4 ZERO3; VMOVI $0,V3.B16
#define FIRST(x,d) VSSHR $6,x.B16,d.B16
#define FIELD(x,d,n) VSHL $n,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define SECOND(x,d) FIELD(x,d,2)
#define THIRD(x,d) FIELD(x,d,4)
#define FOURTH(x,d) FIELD(x,d,6)

// Columns 0,1 become two 8x2 operands. Column 2 remains a single
// 16-byte vector, shared by both halves of the depth block. Loading
// in descending register order makes x,y available as the next u,v.
#define PREP(x,y,z,u,v) \
	VLD3.P 48(R2),[x.B16,y.B16,z.B16]; \
	VZIP1 y.D2,x.D2,u.D2; VZIP2 y.D2,x.D2,v.D2
#define RIGHT3 \
	PREP(V27,V28,V29,V30,V31); PREP(V24,V25,V26,V27,V28); \
	PREP(V21,V22,V23,V24,V25); PREP(V18,V19,V20,V21,V22); \
	PREP(V15,V16,V17,V18,V19); PREP(V12,V13,V14,V15,V16); \
	PREP(V9,V10,V11,V12,V13); PREP(V6,V7,V8,V9,V10)
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define STEP(f,x,y,z) \
	f(V4,V6); f(V5,V7); MM(0,6,x); MM(1,6,z); MM(2,7,y); MM(3,7,z)
#define LOWER \
	STEP(FIRST,30,31,29); STEP(SECOND,27,28,26); STEP(THIRD,24,25,23); STEP(FOURTH,21,22,20)
#define UPPER \
	STEP(FIRST,18,19,17); STEP(SECOND,15,16,14); STEP(THIRD,12,13,11); STEP(FOURTH,9,10,8)
// Keep even lanes from V1 and odd lanes from V3. Swapping both adjacent
// pairs in V3 once is enough. The two cross terms in each row go unused.
#define REDUCE \
	VREV64 V3.S4,V3.S4; VADD V2.S4,V0.S4,V0.S4; VADD V3.S4,V1.S4,V1.S4
#define ROW0 VST1.P V0.D[0],8(R0); VST1.P V1.S[0],4(R0)
#define ROW1 VST1.P V0.D[1],8(R0); VST1.P V1.S[2],4(R0)

TEXT ·threeMM(SB),NOSPLIT,$0-32
	ENTRY
	RIGHT3
pair:
	ZERO4
	CMP $1,R3
	BEQ odd
	FLDPQ 0(R1),(F4,F5)
	LOWER
	FLDPQ 32(R1),(F4,F5)
	UPPER
	REDUCE
	ROW0
	ROW1
	ADD $64,R1
	SUBS $2,R3
	BNE pair
	RET
odd:
	// There are only 32 packed bytes. Scalar D loads zero the high half.
	FLDPD 0(R1),(F4,F5)
	LOWER
	FLDPD 16(R1),(F4,F5)
	UPPER
	REDUCE
	ROW0
	RET

// SDOT and basic AdvSIMD both keep all 24 B vectors deinterleaved.
// VLD2 on 64-bit lanes recovers the code streams of two adjacent rows.
#define COLS \
	VLD3.P 48(R2),[V8.B16,V9.B16,V10.B16]; VLD3.P 48(R2),[V11.B16,V12.B16,V13.B16]; \
	VLD3.P 48(R2),[V14.B16,V15.B16,V16.B16]; VLD3.P 48(R2),[V17.B16,V18.B16,V19.B16]; \
	VLD3.P 48(R2),[V20.B16,V21.B16,V22.B16]; VLD3.P 48(R2),[V23.B16,V24.B16,V25.B16]; \
	VLD3.P 48(R2),[V26.B16,V27.B16,V28.B16]; VLD3.P 48(R2),[V29.B16,V30.B16,V31.B16]
#define FIELDS(op,a,b) \
	ZERO3; FIRST(a,V3); op(8,V8,V9,V10); SECOND(a,V3); op(11,V11,V12,V13); \
	THIRD(a,V3); op(14,V14,V15,V16); FOURTH(a,V3); op(17,V17,V18,V19); \
	FIRST(b,V3); op(20,V20,V21,V22); SECOND(b,V3); op(23,V23,V24,V25); \
	THIRD(b,V3); op(26,V26,V27,V28); FOURTH(b,V3); op(29,V29,V30,V31)
#define DOT(d,m) WORD $(0x4e809460+((m)<<16)+(d))
#define DOT3(i,x,y,z) DOT(0,i); DOT(1,i+1); DOT(2,i+2)
#define EMIT VST1.P V3.D[0],8(R0); VST1.P V3.S[2],4(R0)
#define DOTROW(a,b) \
	FIELDS(DOT3,a,b); \
	VADDP V1.S4,V0.S4,V3.S4; VADDP V2.S4,V2.S4,V4.S4; \
	VADDP V4.S4,V3.S4,V3.S4; EMIT

TEXT ·threeDot(SB),NOSPLIT,$0-32
	ENTRY
	COLS
pair:
	CMP $1,R3
	BEQ odd
	VLD2.P 32(R1),[V4.D2,V5.D2]
	VLD2.P 32(R1),[V6.D2,V7.D2]
	DOTROW(V4,V6)
	DOTROW(V5,V7)
	SUBS $2,R3
	BNE pair
	RET
odd:
	FLDPQ (R1),(F4,F6)
	DOTROW(V4,V6)
	RET

#define MAC(a,x) VSMLAL x.B8,V3.B8,a.H8; VSMLAL2 x.B16,V3.B16,a.H8
#define MAC3(i,x,y,z) MAC(V0,x); MAC(V1,y); MAC(V2,z)
#define MACROW(a,b) \
	FIELDS(MAC3,a,b); \
	VADDP V1.H8,V0.H8,V3.H8; VADDP V2.H8,V2.H8,V4.H8; \
	VADDP V4.H8,V3.H8,V3.H8; VADDP V3.H8,V3.H8,V3.H8; VSXTL V3.H4,V3.S4; EMIT

TEXT ·threeNEON(SB),NOSPLIT,$0-32
	ENTRY
	COLS
pair:
	CMP $1,R3
	BEQ odd
	VLD2.P 32(R1),[V4.D2,V5.D2]
	VLD2.P 32(R1),[V6.D2,V7.D2]
	MACROW(V4,V6)
	MACROW(V5,V7)
	SUBS $2,R3
	BNE pair
	RET
odd:
	FLDPQ (R1),(F4,F6)
	MACROW(V4,V6)
	RET
