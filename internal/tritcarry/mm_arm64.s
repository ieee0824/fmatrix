//go:build !purego

#include "textflag.h"

// z encodes the NEGATIVE of the rounded balanced integer. Multiplication
// in B16 wraps to eight bits before signed SMMLA, not afterwards.
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define BOTH(d,n,m) MM(d,n,m); MM(d+1,n,m+1)
#define ZERO6(a,b,c,d,e,f) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,d.B16; VMOVI $0,e.B16; VMOVI $0,f.B16
#define ZERO12 ZERO6(V0,V1,V2,V3,V4,V5); ZERO6(V6,V7,V8,V9,V10,V11)
#define POWERS \
	VMOVI $3,V27.B16; VMOVI $9,V28.B16; VMOVI $27,V29.B16; \
	VMOVI $81,V30.B16; VMOVI $243,V31.B16
#define INPUTS \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD w+24(FP),R3; MOVD blocks+32(FP),R4; MOVD k+40(FP),R5; \
	MOVD R3,R6; LSR $4,R5,R7; MOVD $3,R9
#define RESET MOVD R3,R6; LSR $5,R5,R7
// Each destination is U[j+1] - 3 U[j]. Descend before discarding U[j].
#define CARRY(a,b,c,d,e,f) \
	VMLS V26.S4,e.S4,f.S4; VMLS V26.S4,d.S4,e.S4; \
	VMLS V26.S4,c.S4,d.S4; VMLS V26.S4,b.S4,c.S4; VMLS V26.S4,a.S4,b.S4; \
	VSSHR $8,f.S4,f.S4; VSSHR $8,e.S4,e.S4; VSSHR $8,d.S4,d.S4; \
	VSSHR $8,c.S4,c.S4; VSSHR $8,b.S4,b.S4
#define OUT2(a,b,c,d,e) \
	VST1.P [a.S4,b.S4,c.S4,d.S4],64(R0); VST1.P [e.S4],16(R0)
#define OUT4(a,b,c,d,e,f,g,h,i,j) \
	VST2.P [a.D2,b.D2],32(R0); VST2.P [c.D2,d.D2],32(R0); \
	VST2.P [e.D2,f.D2],32(R0); VST2.P [g.D2,h.D2],32(R0); VST2.P [i.D2,j.D2],32(R0)

// For two columns, compute all powers in parallel from the original byte.
// Three temporaries suffice when p1 and p2 are consumed early.
#define SIX(d,n,z,m) \
	VMUL V27.B16,z.B16,V24.B16; VMUL V28.B16,z.B16,V25.B16; \
	VMUL V29.B16,z.B16,V26.B16; MM(d,n,m); MM(d+1,24,m); \
	VMUL V30.B16,z.B16,V24.B16; MM(d+2,25,m); \
	VMUL V31.B16,z.B16,V25.B16; MM(d+3,26,m); MM(d+4,24,m); MM(d+5,25,m)
#define LOAD_LEFT VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]
#define LOAD_RIGHT VLD1.P 64(R6),[V20.B16,V21.B16,V22.B16,V23.B16]
#define FIRST2 \
	SIX(0,12,V12,20); SIX(0,13,V13,21); SIX(0,14,V14,22); SIX(0,15,V15,23)
#define SECOND2 \
	SIX(6,16,V16,20); SIX(6,17,V17,21); SIX(6,18,V18,22); SIX(6,19,V19,23)

TEXT ·carry2(SB),NOSPLIT,$0-48
	INPUTS
transpose2:
	VLD2.P 32(R2),[V0.B16,V1.B16]
	VZIP1 V1.D2,V0.D2,V2.D2
	VZIP2 V1.D2,V0.D2,V3.D2
	VST1.P [V2.B16,V3.B16],32(R6)
	SUBS $1,R7
	BNE transpose2
	POWERS
	CMP $2,R4
	BLO tail2
rows2:
	ADD R5<<1,R1,R8
	RESET
	ZERO12
k2:
	LOAD_LEFT
	VLD1.P 64(R8),[V16.B16,V17.B16,V18.B16,V19.B16]
	LOAD_RIGHT
	FIRST2
	SECOND2
	SUBS $1,R7
	BNE k2
	VDUP R9,V26.S4
	CARRY(V0,V1,V2,V3,V4,V5)
	CARRY(V6,V7,V8,V9,V10,V11)
	OUT2(V1,V2,V3,V4,V5)
	OUT2(V7,V8,V9,V10,V11)
	MOVD R8,R1
	SUB $2,R4
	CMP $2,R4
	BHS rows2
tail2:
	CBZ R4,done2
	RESET
	ZERO6(V0,V1,V2,V3,V4,V5)
last2:
	LOAD_LEFT
	LOAD_RIGHT
	FIRST2
	SUBS $1,R7
	BNE last2
	VDUP R9,V26.S4
	CARRY(V0,V1,V2,V3,V4,V5)
	OUT2(V1,V2,V3,V4,V5)
done2:
	RET

// Four columns and two blocks require 24 accumulators. The other eight
// registers hold the right pair (24,25), two powers for each block
// (26,27 and 28,29), and multipliers 3 and 9. Advance the two independent
// chains 0->2->4 and 1->3->5 by multiplying by nine.
#define NINE(a,b) VMUL V31.B16,a.B16,a.B16; VMUL V31.B16,b.B16,b.B16
#define STEP4 \
	FMOVQ.P 16(R1),F26; FMOVQ.P 16(R8),F27; FLDPQ.P 32(R6),(F24,F25); \
	VMUL V30.B16,V26.B16,V28.B16; VMUL V30.B16,V27.B16,V29.B16; \
	BOTH(0,26,24); BOTH(12,27,24); NINE(V26,V27); \
	BOTH(2,28,24); BOTH(14,29,24); NINE(V28,V29); \
	BOTH(4,26,24); BOTH(16,27,24); NINE(V26,V27); \
	BOTH(6,28,24); BOTH(18,29,24); NINE(V28,V29); \
	BOTH(8,26,24); BOTH(20,27,24); BOTH(10,28,24); BOTH(22,29,24)
#define FIRST4 \
	CARRY(V0,V2,V4,V6,V8,V10); CARRY(V1,V3,V5,V7,V9,V11); \
	OUT4(V2,V3,V4,V5,V6,V7,V8,V9,V10,V11)
#define SECOND4 \
	CARRY(V12,V14,V16,V18,V20,V22); CARRY(V13,V15,V17,V19,V21,V23); \
	OUT4(V14,V15,V16,V17,V18,V19,V20,V21,V22,V23)
// The final ten rows have room for the five independent multipliers.
#define TWELVE(n,z,m) \
	VMUL V27.B16,z.B16,V24.B16; VMUL V28.B16,z.B16,V25.B16; \
	VMUL V29.B16,z.B16,V26.B16; BOTH(0,n,m); BOTH(2,24,m); \
	VMUL V30.B16,z.B16,V24.B16; BOTH(4,25,m); \
	VMUL V31.B16,z.B16,V25.B16; BOTH(6,26,m); BOTH(8,24,m); BOTH(10,25,m)

TEXT ·carry4(SB),NOSPLIT,$0-48
	INPUTS
transpose4:
	VLD4.P 64(R2),[V0.B16,V1.B16,V2.B16,V3.B16]
	VZIP1 V1.D2,V0.D2,V4.D2
	VZIP1 V3.D2,V2.D2,V5.D2
	VZIP2 V1.D2,V0.D2,V6.D2
	VZIP2 V3.D2,V2.D2,V7.D2
	VST1.P [V4.B16,V5.B16,V6.B16,V7.B16],64(R6)
	SUBS $1,R7
	BNE transpose4
	CMP $2,R4
	BLO tail4
	VMOVI $3,V30.B16
	VMOVI $9,V31.B16
rows4:
	ADD R5<<1,R1,R8
	RESET
	ZERO12
	ZERO6(V12,V13,V14,V15,V16,V17)
	ZERO6(V18,V19,V20,V21,V22,V23)
k4:
	STEP4
	STEP4
	STEP4
	STEP4
	SUBS $1,R7
	BNE k4
	VDUP R9,V26.S4
	FIRST4
	SECOND4
	MOVD R8,R1
	SUB $2,R4
	CMP $2,R4
	BHS rows4
tail4:
	CBZ R4,done4
	POWERS
	RESET
	ZERO12
last4:
	LOAD_LEFT
	VLD1.P 64(R6),[V16.B16,V17.B16,V18.B16,V19.B16]
	LOAD_RIGHT
	TWELVE(12,V12,16)
	TWELVE(13,V13,18)
	TWELVE(14,V14,20)
	TWELVE(15,V15,22)
	SUBS $1,R7
	BNE last4
	VDUP R9,V26.S4
	FIRST4
done4:
	RET
