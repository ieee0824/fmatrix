//go:build !purego

#include "textflag.h"

// Six pairs of rows. V0..V11 are the accumulators, V12..V23 hold the
// packed halves of the rows. V24..V27 first receive B and are reused
// as four temporaries after the zip to V28..V31.
#define CLEAR(a,b,c,d) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define LOAD_B \
	VLD4.P 64(R2),[V24.B16,V25.B16,V26.B16,V27.B16]; \
	VZIP1 V25.D2,V24.D2,V28.D2; VZIP1 V27.D2,V26.D2,V29.D2; \
	VZIP2 V25.D2,V24.D2,V30.D2; VZIP2 V27.D2,V26.D2,V31.D2
#define FIRST(x,d) VSSHR $6,x.B16,d.B16
#define FIELD(x,d,n) VSHL $n,x.B16,d.B16; VSSHR $6,d.B16,d.B16
#define SECOND(x,d) FIELD(x,d,2)
#define THIRD(x,d) FIELD(x,d,4)
#define FOURTH(x,d) FIELD(x,d,6)
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define MM12(f) \
	LOAD_B; \
	f(V12,V24); f(V14,V25); f(V16,V26); f(V18,V27); \
	MM(0,24,28); MM(1,24,29); MM(2,25,28); MM(3,25,29); \
	MM(4,26,28); MM(5,26,29); MM(6,27,28); MM(7,27,29); \
	f(V20,V24); f(V22,V25); f(V13,V26); f(V15,V27); \
	MM(8,24,28); MM(9,24,29); MM(10,25,28); MM(11,25,29); \
	MM(0,26,30); MM(1,26,31); MM(2,27,30); MM(3,27,31); \
	f(V17,V24); f(V19,V25); f(V21,V26); f(V23,V27); \
	MM(4,24,30); MM(5,24,31); MM(6,25,30); MM(7,25,31); \
	MM(8,26,30); MM(9,26,31); MM(10,27,30); MM(11,27,31)
#define HALF(a,b,c,d,e,f) \
	FLDPQ a(R1),(F12,F13); FLDPQ b(R1),(F14,F15); FLDPQ c(R1),(F16,F17); \
	FLDPQ d(R1),(F18,F19); FLDPQ e(R1),(F20,F21); FLDPQ f(R1),(F22,F23); \
	MM12(FIRST); MM12(SECOND); MM12(THIRD); MM12(FOURTH)

// Each pair of vectors contains columns (0,1) and (2,3) for two rows.
// ST2 on 64-bit lanes writes those rows in order, without explicit ZIPs.
TEXT ·wideMM(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD data+8(FP),R1
	MOVD b+16(FP),R2
	MOVD strips+24(FP),R3
next:
	CLEAR(V0,V1,V2,V3)
	CLEAR(V4,V5,V6,V7)
	CLEAR(V8,V9,V10,V11)
	HALF(0,64,128,192,256,320)
	HALF(32,96,160,224,288,352)
	VST2.P [V0.D2,V1.D2],32(R0)
	VST2.P [V2.D2,V3.D2],32(R0)
	VST2.P [V4.D2,V5.D2],32(R0)
	VST2.P [V6.D2,V7.D2],32(R0)
	VST2.P [V8.D2,V9.D2],32(R0)
	VST2.P [V10.D2,V11.D2],32(R0)
	ADD $384,R1
	SUB $512,R2
	SUBS $1,R3
	BNE next
	RET
