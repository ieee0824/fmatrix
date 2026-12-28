//go:build arm64 && !purego

#include "textflag.h"

// Each group of ten rows needs six 32-bit accumulators per pair of
// right columns. One left vector holds even and odd octets. The right
// input is shared with the five-product reader, in (K/8, N, 8) order.
#define INPUTS \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD w+16(FP),R2; \
	MOVD m+24(FP),R3; MOVD k+32(FP),R4
#define ZERO6(a,b,c,d,e,f) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,d.B16; VMOVI $0,e.B16; VMOVI $0,f.B16
#define RESET \
	MOVD R2,R5; MOVD R4,R6; \
	ZERO6(V0,V1,V2,V3,V4,V5); ZERO6(V6,V7,V8,V9,V10,V11)
#define POWERS \
	VMOVI $3,V27.B16; VMOVI $9,V28.B16; VMOVI $27,V29.B16; \
	VMOVI $81,V30.B16; VMOVI $243,V31.B16
#define MM(d,q,b) WORD $(0x4e80a400+((b)<<16)+((q)<<5)+(d))
#define MM2(d,q,b) MM(d,q,b); MM((d)+1,q,(b)+1)
#define MM3(d,q) MM2(d,q,22); MM((d)+2,q,24)
#define MM4(d,q) MM2(d,q,24); MM2((d)+2,q,26)

// MOVI V26.4S, #3. The unpacked 32-bit multiplier is needed only after
// all byte projections have been consumed (V26 is scratch in 6/8).
#define THREE WORD $0x4f00047a
// q has the opposite sign from the nearest balanced byte. Recover in
// descending order, modulo 2^32. Only then shift the signed numerator.
#define UNDO(a,b,c,d,e,f) \
	VMLS V26.S4,e.S4,f.S4; VMLS V26.S4,d.S4,e.S4; \
	VMLS V26.S4,c.S4,d.S4; VMLS V26.S4,b.S4,c.S4; VMLS V26.S4,a.S4,b.S4; \
	VSSHR $8,f.S4,f.S4; VSSHR $8,e.S4,e.S4; \
	VSSHR $8,d.S4,d.S4; VSSHR $8,c.S4,c.S4; VSSHR $8,b.S4,b.S4

// 12 accumulators. The five multiplications are independent.
#define STEP4(q,v,b) \
	VMUL V27.B16,v.B16,V20.B16; VMUL V28.B16,v.B16,V21.B16; \
	VMUL V29.B16,v.B16,V22.B16; MM2(0,q,b); \
	VMUL V30.B16,v.B16,V23.B16; VMUL V31.B16,v.B16,V24.B16; \
	MM2(2,20,b); MM2(4,21,b); MM2(6,22,b); MM2(8,23,b); MM2(10,24,b)
#define RIGHT4 VLD1.P 64(R5),[V16.B16,V17.B16,V18.B16,V19.B16]
TEXT ·six4(SB),NOSPLIT,$0-40
	INPUTS
	POWERS
	THREE
rows4:
	RESET
inner4:
	VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]
	RIGHT4
	STEP4(12,V12,16)
	STEP4(13,V13,18)
	RIGHT4
	STEP4(14,V14,16)
	STEP4(15,V15,18)
	SUBS $32,R6
	BNE inner4
	UNDO(V0,V2,V4,V6,V8,V10)
	UNDO(V1,V3,V5,V7,V9,V11)
	VST2.P [V2.D2,V3.D2],32(R0)
	VST2.P [V4.D2,V5.D2],32(R0)
	VST2.P [V6.D2,V7.D2],32(R0)
	VST2.P [V8.D2,V9.D2],32(R0)
	VST2.P [V10.D2,V11.D2],32(R0)
	SUBS $10,R3
	BNE rows4
	RET

// 18 accumulators. Keep all five powers and recycle two temporaries.
#define STEP6(q,v) \
	VLD1.P 48(R5),[V22.B16,V23.B16,V24.B16]; \
	VMUL V27.B16,v.B16,V25.B16; VMUL V28.B16,v.B16,V26.B16; \
	MM3(0,q); MM3(3,25); VMUL V29.B16,v.B16,V25.B16; \
	MM3(6,26); VMUL V30.B16,v.B16,V26.B16; \
	MM3(9,25); VMUL V31.B16,v.B16,V25.B16; MM3(12,26); MM3(15,25)
TEXT ·six6(SB),NOSPLIT,$0-40
	INPUTS
	POWERS
rows6:
	RESET
	ZERO6(V12,V13,V14,V15,V16,V17)
inner6:
	VLD1.P 64(R1),[V18.B16,V19.B16,V20.B16,V21.B16]
	STEP6(18,V18)
	STEP6(19,V19)
	STEP6(20,V20)
	STEP6(21,V21)
	SUBS $32,R6
	BNE inner6
	THREE
	UNDO(V0,V3,V6,V9,V12,V15)
	UNDO(V1,V4,V7,V10,V13,V16)
	UNDO(V2,V5,V8,V11,V14,V17)
	VST3.P [V3.D2,V4.D2,V5.D2],48(R0)
	VST3.P [V6.D2,V7.D2,V8.D2],48(R0)
	VST3.P [V9.D2,V10.D2,V11.D2],48(R0)
	VST3.P [V12.D2,V13.D2,V14.D2],48(R0)
	VST3.P [V15.D2,V16.D2,V17.D2],48(R0)
	SUBS $10,R3
	BNE rows6
	RET

// 24 accumulators. Only two powers fit, so multiply the even and odd
// projections independently by nine (q,9q,81q and 3q,27q,243q).
#define STEP8 \
	FMOVQ.P 16(R1),F28; VLD1.P 64(R5),[V24.B16,V25.B16,V26.B16,V27.B16]; \
	VMUL V30.B16,V28.B16,V29.B16; MM4(0,28); \
	VMUL V31.B16,V28.B16,V28.B16; MM4(4,29); \
	VMUL V31.B16,V29.B16,V29.B16; MM4(8,28); \
	VMUL V31.B16,V28.B16,V28.B16; MM4(12,29); \
	VMUL V31.B16,V29.B16,V29.B16; MM4(16,28); MM4(20,29)
TEXT ·six8(SB),NOSPLIT,$0-40
	INPUTS
	VMOVI $3,V30.B16
	VMOVI $9,V31.B16
rows8:
	RESET
	ZERO6(V12,V13,V14,V15,V16,V17)
	ZERO6(V18,V19,V20,V21,V22,V23)
inner8:
	STEP8
	STEP8
	STEP8
	STEP8
	SUBS $32,R6
	BNE inner8
	THREE
	UNDO(V0,V4,V8,V12,V16,V20)
	UNDO(V1,V5,V9,V13,V17,V21)
	UNDO(V2,V6,V10,V14,V18,V22)
	UNDO(V3,V7,V11,V15,V19,V23)
	VST4.P [V4.D2,V5.D2,V6.D2,V7.D2],64(R0)
	VST4.P [V8.D2,V9.D2,V10.D2,V11.D2],64(R0)
	VST4.P [V12.D2,V13.D2,V14.D2,V15.D2],64(R0)
	VST4.P [V16.D2,V17.D2,V18.D2,V19.D2],64(R0)
	VST4.P [V20.D2,V21.D2,V22.D2,V23.D2],64(R0)
	SUBS $10,R3
	BNE rows8
	RET
