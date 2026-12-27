//go:build !purego && !armprobe

#include "textflag.h"

// From a bitmap of permitted adjacencies, keep alternate bits in each
// run, starting at its low end. See lowPairs in quota_hot.go.
#define LOW(x) \
	BICW x<<1, x, R10; ANDW $0xaaaaaaaa, R10; ADDW x, R10; \
	EORW $0xaaaaaaaa, R10; ANDW R10, x
// Pop one index from R6. Order of ranks is near first, then across.
#define POP \
	RBITW R6, R9; CLZW R9, R9; SUBW $1, R6, R11; ANDW R11, R6
// Fetch x and y in a single halfword. Bit 4 of the pop index chooses
// the second half of the bias table. Neither field depends on A's values.
#define EDGE(out) \
	POP; ANDW $15, R9, R11; MOVHU (R1)(R11), R12; \
	ANDW $16, R9; LSRW $8, R12, R13; ORRW R9<<3, R13; \
	MOVHU (R3)(R13<<1), out; ADDW R12.UXTB, out, out

TEXT ·localCodes(SB),NOSPLIT,$0-41
	MOVD dst+0(FP), R0
	MOVD cols+8(FP), R1
	MOVD label+16(FP), R2
	MOVD bias+24(FP), R3
	MOVD rows+32(FP), R4
	VLD1.P 64(R2), [V16.B16,V17.B16,V18.B16,V19.B16]
	VLD1 (R2), [V20.B16,V21.B16,V22.B16,V23.B16]
	VEOR V27.B16, V27.B16, V27.B16
	MOVD $0x8040201008040201, R5
	VDUP R5, V28.D2
	VMOVI $64, V29.B16
	VMOVI $1, V30.B16
	VMOVI $128, V31.B16
row:
	VLD1 (R1), [V0.B16]
	// Every byte must be strictly below its successor, including
	// the sentinel 128. The sum of 1..16 copies of 255 never wraps to 0.
	VEXT $1, V31.B16, V0.B16, V1.B16
	VCMHS V1.B16, V0.B16, V2.B16
	VADDV V2.B16, V2
	VMOV V2.B[0], R5
	// Map all 16 column numbers to their half indices.
	VTBL V0.B16, [V16.B16,V17.B16,V18.B16,V19.B16], V3.B16
	VSUB V29.B16, V0.B16, V4.B16
	VTBX V4.B16, [V20.B16,V21.B16,V22.B16,V23.B16], V3.B16
	CBNZ R5, bad
	VEXT $1, V31.B16, V3.B16, V4.B16
	VEOR V4.B16, V3.B16, V4.B16
	VCMEQ $0, V4.B16, V5.B16
	VCMEQ V30.B16, V4.B16, V6.B16
	VAND V30.B16, V3.B16, V7.B16
	VSUB V7.B16, V27.B16, V7.B16
	VAND V28.B16, V5.B16, V5.B16
	VAND V28.B16, V6.B16, V6.B16
	VAND V5.B16, V7.B16, V7.B16
	// Three 16-bit masks: same half, same right half, same parent
	// across its midpoint. Weights repeat every eight positions.
	VADDP V7.B16, V5.B16, V8.B16
	VADDP V27.B16, V6.B16, V9.B16
	VADDP V9.B16, V8.B16, V10.B16
	VADDP V10.B16, V10.B16, V11.B16
	FMOVD F11, R5
	UBFX $16, R5, $16, R7
	EORW R7, R5, R6
	ANDW $65535, R6
	LSR $32, R5, R8
	RBITW R7, R7
	LOW(R6)
	LOW(R7)
	RBITW R7, R7
	ORRW R7, R6
	ORRW R6<<1, R6, R7
	ORRW R7>>1, R7
	BICW R7, R8
	ORRW R8<<16, R6
	MOVW R6, R7
	EDGE(R14)
	EDGE(R15)
	EDGE(R16)
	EDGE(R17)
	ORRW R16<<10, R14
	ORRW R17<<21, R14
	EDGE(R16)
	EDGE(R17)
	ORRW R16<<10, R15
	ORRW R17<<21, R15
	STPW (R14,R15), (R0)
	// There are exactly four unused positions. Extract them in order.
	EORW R7, R6
	ORRW R6>>16, R6
	ORRW R6<<1, R6
	MVNW R6, R6
	POP
	MOVBU (R1)(R9), R14
	POP
	MOVBU (R1)(R9), R15
	POP
	MOVBU (R1)(R9), R16
	RBITW R6, R9
	CLZW R9, R9
	MOVBU (R1)(R9), R17
	ORRW R15<<8, R14
	ORRW R16<<16, R14
	ORRW R17<<24, R14
	MOVW R14, 8(R0)
	ADD $12, R0
	ADD $16, R1
	SUBS $1, R4
	BNE row
	MOVD $1, R5
	MOVB R5, ok+40(FP)
	RET
bad:
	MOVB ZR, ok+40(FP)
	RET
