//go:build arm64 && !purego

#include "textflag.h"

// One vector of q contains two sets of five rows, with 8 K positions
// first for the even set, then the same positions for the odd set.
// Each right octet is replicated in both halves. The low byte of
// 3^j*q supplies signed component j. No saturated instructions here.
#define CONSTANTS \
	VMOVI $3,V6.B16; VMOVI $9,V7.B16; VMOVI $27,V8.B16; \
	VMOVI $81,V9.B16; VMOVI $243,V10.B16; MOVD $3,R8
#define ZERO \
	VMOVI $0,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16; \
	VMOVI $0,V3.B16; VMOVI $0,V4.B16; VMOVI $0,V5.B16
#define DOT(d,x,b) WORD $(0x4e809400+((b)<<16)+((x)<<5)+(d))
#define STEP(base,v,x,b) \
	DOT(base,x,b); \
	VMUL V6.B16,v.B16,V11.B16; DOT((base)+1,11,b); \
	VMUL V7.B16,v.B16,V11.B16; DOT((base)+2,11,b); \
	VMUL V8.B16,v.B16,V11.B16; DOT((base)+3,11,b); \
	VMUL V9.B16,v.B16,V11.B16; DOT((base)+4,11,b); \
	VMUL V10.B16,v.B16,V11.B16; DOT((base)+5,11,b)
#define GROUP(base,p,first) \
	VLD1.P 64(p),[V12.B16,V13.B16,V14.B16,V15.B16]; \
	STEP(base,V12,12,first); STEP(base,V13,13,(first)+1); \
	STEP(base,V14,14,(first)+2); STEP(base,V15,15,(first)+3)

// Fold adjacent K partials. The six pairs U0..U5 become three
// vectors, then EXT supplies U1..U5 in the matching lanes. Because
// the packed code is negative, the answer is (U[j+1]-3*U[j])>>8.
// Recover full 32-bit numerators modulo 2^32 before shifting.
#define PAIRS \
	VADDP V1.S4,V0.S4,V0.S4; VADDP V3.S4,V2.S4,V1.S4; \
	VADDP V5.S4,V4.S4,V2.S4
#define EMIT \
	VEXT $8,V1.B16,V0.B16,V12.B16; VEXT $8,V2.B16,V1.B16,V13.B16; \
	VEXT $8,V2.B16,V2.B16,V14.B16; \
	VMLS V11.S4,V0.S4,V12.S4; VMLS V11.S4,V1.S4,V13.S4; VMLS V11.S4,V2.S4,V14.S4; \
	VSSHR $8,V12.S4,V12.S4; VSSHR $8,V13.S4,V13.S4; VSSHR $8,V14.S4,V14.S4; \
	VST1.P [V12.S4,V13.S4],32(R0); FMOVD.P F14,8(R0)

// K = 128. The 16 duplicated octets stay live across every group.
TEXT ·dot128(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD z+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	CONSTANTS
	VLD4R.P 32(R2),[V16.D2,V17.D2,V18.D2,V19.D2]
	VLD4R.P 32(R2),[V20.D2,V21.D2,V22.D2,V23.D2]
	VLD4R.P 32(R2),[V24.D2,V25.D2,V26.D2,V27.D2]
	VLD4R.P 32(R2),[V28.D2,V29.D2,V30.D2,V31.D2]
row:
	ZERO
	GROUP(0,R1,16)
	GROUP(0,R1,20)
	GROUP(0,R1,24)
	GROUP(0,R1,28)
	VDUP R8,V11.S4
	PAIRS
	EMIT
	SUBS $10,R3
	BNE row
	RET

// K > 128. Stream each group of 32 B values once for twenty rows.
// R1 and R5 are the starts of the two consecutive ten-row blocks.
TEXT ·dotLong(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD z+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	MOVD k+32(FP),R4
	CONSTANTS
next:
	CMP $20,R3
	BLO last
	ADD R4<<1,R1,R5
	MOVD R2,R6
	MOVD R4,R7
	ZERO
	VMOVI $0,V20.B16
	VMOVI $0,V21.B16
	VMOVI $0,V22.B16
	VMOVI $0,V23.B16
	VMOVI $0,V24.B16
	VMOVI $0,V25.B16
pair:
	VLD4R.P 32(R6),[V16.D2,V17.D2,V18.D2,V19.D2]
	GROUP(0,R1,16)
	GROUP(20,R5,16)
	SUBS $32,R7
	BNE pair
	VDUP R8,V11.S4
	PAIRS
	EMIT
	VADDP V21.S4,V20.S4,V0.S4
	VADDP V23.S4,V22.S4,V1.S4
	VADDP V25.S4,V24.S4,V2.S4
	EMIT
	MOVD R5,R1
	SUB $20,R3
	B next
last:
	CBZ R3,done
	MOVD R4,R7
	ZERO
single:
	VLD4R.P 32(R2),[V16.D2,V17.D2,V18.D2,V19.D2]
	GROUP(0,R1,16)
	SUBS $32,R7
	BNE single
	VDUP R8,V11.S4
	PAIRS
	EMIT
done:
	RET
