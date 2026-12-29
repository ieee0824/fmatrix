//go:build arm64 && !purego

#include "textflag.h"

// Test the bit for each original code and convert it to that byte's
// positional weight in its octet. Pairwise adds cannot carry because
// their summands have disjoint bits. Only the low half is stored.
#define BIT_AT(x,y) \
	VUSHR $3,x.B16,y.B16; VAND V31.B16,x.B16,x.B16; \
	VTBL y.B16,[V26.B16,V27.B16],y.B16; VTBL x.B16,[V28.B16],x.B16; \
	VCMTST y.B16,x.B16,x.B16; VAND V29.B16,x.B16,x.B16

TEXT ·repair28Vectors(SB),NOSPLIT,$0-32
	MOVD z+0(FP),R0
	MOVD blocks+8(FP),R1
	MOVD dst+16(FP),R2
	MOVD table+24(FP),R3
	VLD1 (R3),[V26.B16,V27.B16,V28.B16]
	VMOVI $7,V31.B16
	VDUP V28.D[0],V29.D2
move64:
	VLD1.P 64(R0),[V0.B16,V1.B16,V2.B16,V3.B16]
	BIT_AT(V0,V4)
	BIT_AT(V1,V5)
	BIT_AT(V2,V6)
	BIT_AT(V3,V7)
	VADDP V1.B16,V0.B16,V0.B16
	VADDP V3.B16,V2.B16,V2.B16
	VADDP V2.B16,V0.B16,V0.B16
	VADDP V0.B16,V0.B16,V0.B16
	VST1.P [V0.B8],8(R2)
	SUBS $1,R1
	BNE move64
	RET
