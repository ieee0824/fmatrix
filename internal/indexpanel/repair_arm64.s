//go:build !armprobe && !purego

#include "textflag.h"
#include "direct16_arm64.h"

// Each word is a gap and two byte indices. A gap marker has the
// same two indices, so the difference is exactly zero. Its address
// is within the matrix because a real correction follows it.
TEXT ·correctSwaps(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD b+8(FP),R1
	MOVD patch+16(FP),R2
	MOVD count+24(FP),R3
again:
	MOVWU.P 4(R2),R4
	AND $65535,R4,R5
	UBFX $16,R4,$8,R6
	LSR $24,R4,R7
	ADD R5<<4,R0
	FMOVS (R1)(R6<<2),F0
	FMOVS (R1)(R7<<2),F1
	VLD1 (R0),[V3.S4]
	WORD $0x0e212002 // SSUBL V2.8H,V0.8B,V1.8B
	WORD $0x0e621063 // SADDW V3.4S,V3.4S,V2.4H
	VST1.P [V3.S4],16(R0)
	SUBS $1,R3
	BNE again
	RET

TEXT ·scatter16(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD b+8(FP),R1
	MOVD positions+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD count+32(FP),R17
scatter:
	MOVWU.P 4(R3),R4
	ADD R4<<4,R0,R5
	SUM16
	VSXTL V0.H4,V0.S4
	VST1 [V0.S4],(R5)
	SUBS $1,R17
	BNE scatter
	RET

// The row already contains sign-extended low 16 bits. Restore its
// wrapping representation before applying each exact discrepancy.
TEXT ·correctResiduals(SB),NOSPLIT,$0-32
	MOVD dst+0(FP),R0
	MOVD w+8(FP),R1
	MOVD patch+16(FP),R2
	MOVD count+24(FP),R3
again:
	MOVWU.P 4(R2),R4
	AND $65535,R4,R5
	LSR $16,R4,R6
	ADD R5<<4,R0
	FMOVD (R1)(R6<<3),F2
	VLD1 (R0),[V3.S4]
	WORD $0x0e612863 // XTN V3.4H,V3.4S
	VADD V2.H4,V3.H4,V3.H4
	VSXTL V3.H4,V3.S4
	VST1.P [V3.S4],16(R0)
	SUBS $1,R3
	BNE again
	RET
