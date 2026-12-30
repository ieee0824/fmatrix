//go:build arm64 && !purego

#include "textflag.h"

// The VMUL consumes only a temporary. Both 16-entry tables fit
// in one register each. See TestScan28RectangleLimit.
#define VETO(x,y) \
	VMUL V30.B16,x.B16,x.B16; \
	VUSHR $4,x.B16,y.B16; VAND V31.B16,x.B16,x.B16; \
	VTBL y.B16,[V26.B16],y.B16; VTBL x.B16,[V27.B16],x.B16; \
	VAND y.B16,x.B16,x.B16

TEXT ·nibble28Vectors(SB),NOSPLIT,$0-25
	MOVD z+0(FP),R0
	MOVD size+8(FP),R1
	MOVD table+16(FP),R2
	VLD1 (R2),[V26.B16,V27.B16]
	VMOVI $9,V30.B16
	VMOVI $15,V31.B16
#include "scan28_loop.h"
