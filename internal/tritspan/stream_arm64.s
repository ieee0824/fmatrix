//go:build !purego

#include "textflag.h"

// V0..V23 hold 48 pairs of partial dot products, V24..V27 are
// temporary, V28..V31 hold 32 depths of the untransposed right.
// One column keeps only lanes 0 and 2 of each SMMLA accumulator.
#define MM(d,x,y) WORD $(0x4e80a400+((y)<<16)+((x)<<5)+(d))
#define ZERO4(a,b,c,d) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define ZERO8 ZERO4(V0,V1,V2,V3); ZERO4(V4,V5,V6,V7)
#define ZERO16 ZERO8; ZERO4(V8,V9,V10,V11); ZERO4(V12,V13,V14,V15)
#define ZERO24 ZERO16; ZERO4(V16,V17,V18,V19); ZERO4(V20,V21,V22,V23)
#define RESET MOVD R2,R5; LSR $5,R4,R6

// A 16-row strip at depth t is a pair of vectors. Apply rounded
// right shifts on the original packed bytes before accumulation.
#define STEP16(ptr,d,y) \
	FLDPQ.P 32(ptr),(F24,F25); \
	VSRSHR $6,V24.B16,V26.B16; VSRSHR $6,V25.B16,V27.B16; \
	MM(d+3,24,y); MM(d+7,25,y); \
	MM(d,26,y); VSRSHR $4,V24.B16,V26.B16; \
	MM(d+4,27,y); VSRSHR $4,V25.B16,V27.B16; \
	MM(d+1,26,y); VSRSHR $2,V24.B16,V26.B16; \
	MM(d+5,27,y); VSRSHR $2,V25.B16,V27.B16; \
	MM(d+2,26,y); MM(d+6,27,y)
#define STEP32(y) STEP16(R1,0,y); STEP16(R8,8,y)
#define STEP48(y) STEP32(y); STEP16(R9,16,y)
#define STEP8(y) \
	FMOVQ.P 16(R1),F24; \
	VSRSHR $6,V24.B16,V25.B16; VSRSHR $4,V24.B16,V26.B16; VSRSHR $2,V24.B16,V27.B16; \
	MM(3,24,y); MM(0,25,y); MM(1,26,y); MM(2,27,y)

// Descending order preserves the predecessor until its last use.
#define RECOVER(a,b,c,d) \
	VMLS V24.S4,c.S4,d.S4; VMLS V24.S4,b.S4,c.S4; VMLS V24.S4,a.S4,b.S4
#define OUTPUT8(a,b,c,d) RECOVER(a,b,c,d); STORE8(a,b,c,d)
#define OUTPUT16 OUTPUT8(V0,V1,V2,V3); OUTPUT8(V4,V5,V6,V7)
#define OUTPUT32 OUTPUT16; OUTPUT8(V8,V9,V10,V11); OUTPUT8(V12,V13,V14,V15)
#define OUTPUT48 OUTPUT32; OUTPUT8(V16,V17,V18,V19); OUTPUT8(V20,V21,V22,V23)

// Short tail bytes store four signed two-bit fields. Rows are
// interleaved by eight bytes. A singleton needs just one LDR D.
#define TAIL \
	VSSHR $6,V24.B16,V25.B16; VSHL $2,V24.B16,V26.B16; \
	VSHL $4,V24.B16,V27.B16; VSHL $6,V24.B16,V24.B16; \
	VSSHR $6,V26.B16,V26.B16; VSSHR $6,V27.B16,V27.B16; VSSHR $6,V24.B16,V24.B16; \
	MM(0,25,28); MM(0,26,29); MM(0,27,30); MM(0,24,31)

TEXT ·spanStream1(SB),NOSPLIT,$0-48
#define RIGHT VLD1.P 32(R5),[V28.B8,V29.B8,V30.B8,V31.B8]
#define STORE8(a,b,c,d) \
	VUZP1 b.S4,a.S4,V25.S4; VUZP1 d.S4,c.S4,V26.S4; FSTPQ.P (F25,F26),32(R0)
#define STORE2 VUZP1 V0.S4,V0.S4,V0.S4; FMOVD.P F0,8(R0)
#define STORE1 FMOVS F0,(R0)
#include "stream_body.h"
#undef RIGHT
#undef STORE8
#undef STORE2
#undef STORE1

TEXT ·spanStream2(SB),NOSPLIT,$0-48
#define RIGHT \
	VLD2.P 32(R5),[V24.B16,V25.B16]; VLD2.P 32(R5),[V26.B16,V27.B16]; \
	VZIP1 V25.D2,V24.D2,V28.D2; VZIP2 V25.D2,V24.D2,V29.D2; \
	VZIP1 V27.D2,V26.D2,V30.D2; VZIP2 V27.D2,V26.D2,V31.D2
#define STORE8(a,b,c,d) VST1.P [a.B16,b.B16,c.B16,d.B16],64(R0)
#define STORE2 FMOVQ.P F0,16(R0)
#define STORE1 FMOVD F0,(R0)
#include "stream_body.h"
