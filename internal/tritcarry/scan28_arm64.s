//go:build arm64 && !purego

#include "textflag.h"

// Process four vectors before checking the reduction. Every table
// access after the initial 48-byte load is within SIMD registers.
#define VETO(x,y) \
	VUSHR $3,x.B16,y.B16; VAND V31.B16,x.B16,x.B16; \
	VTBL y.B16,[V26.B16,V27.B16],y.B16; VTBL x.B16,[V28.B16],x.B16; \
	VAND y.B16,x.B16,x.B16

TEXT ·scan28Vectors(SB),NOSPLIT,$0-25
	MOVD z+0(FP),R0
	MOVD size+8(FP),R1
	MOVD table+16(FP),R2
	VLD1 (R2),[V26.B16,V27.B16,V28.B16]
	VMOVI $7,V31.B16
scan:
	FLDPQ.P 32(R0),(F0,F1)
	FLDPQ.P 32(R0),(F2,F3)
	VETO(V0,V4)
	VETO(V1,V5)
	VETO(V2,V6)
	VETO(V3,V7)
	VORR V1.B16,V0.B16,V0.B16
	VORR V3.B16,V2.B16,V2.B16
	VORR V2.B16,V0.B16,V0.B16
	VUMAXV V0.B16,V0
	VMOV V0.B[0],R3
	CBNZ R3,reject
	SUBS $64,R1
	BNE scan
	MOVD $1,R3
	MOVB R3,ret+24(FP)
	RET
reject:
	MOVB ZR,ret+24(FP)
	RET
