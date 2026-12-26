//go:build !armprobe && !purego

#include "textflag.h"

// All variants feed R8..R15 in reference order. Preserve the exact
// same reduction tree, table layout and output stream as circleTenRows.
#define SUM \
	FMOVD (R4)(R8<<3),F0; FMOVD (R4)(R9<<3),F1; \
	FMOVD (R4)(R10<<3),F2; FMOVD (R4)(R11<<3),F3; \
	FMOVD (R4)(R12<<3),F4; FMOVD (R4)(R13<<3),F5; \
	FMOVD (R4)(R14<<3),F6; FMOVD (R4)(R15<<3),F7; \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; \
	VADD V5.H4,V4.H4,V4.H4; VADD V7.H4,V6.H4,V6.H4; \
	VADD V2.H4,V0.H4,V0.H4; VADD V6.H4,V4.H4,V4.H4; \
	WORD $0x0e640000; VST1.P [V0.S4],16(R0); SUBS $1,R5

#define WIDE \
	VUSHR $4,V8.B8,V11.B8; VZIP1 V11.B8,V8.B8,V8.B8; VAND V21.B8,V8.B8,V8.B8; \
	VCMTST V20.B8,V10.B8,V10.B8; VSHL $1,V8.B8,V8.B8; VSUB V10.B8,V8.B8,V8.B8; \
	VZIP1 V8.B16,V9.B16,V12.B16; VMOV V12.D[0],R6; VMOV V12.D[1],R7; \
	AND $65535,R6,R8; UBFX $16,R6,$16,R9; UBFX $32,R6,$16,R10; LSR $48,R6,R11; \
	AND $65535,R7,R12; UBFX $16,R7,$16,R13; UBFX $32,R7,$16,R14; LSR $48,R7,R15

TEXT ·circleTransferRows(SB),NOSPLIT,$0-56
	MOVD dst+0(FP), R0
	MOVD low+8(FP), R1
	MOVD tags+16(FP), R2
	MOVD high+24(FP), R3
	MOVD table+32(FP), R4
	MOVD rows+40(FP), R5
	MOVD path+48(FP),R6
	CMP $3,R6
	BEQ integer
	MOVD $0x8040201008040201,R7
	VMOV R7,V20.D[0]
	VMOVI $15,V21.B8
	CMP $2,R6
	BEQ vector
wide:
	MOVHU.P 2(R2),R6
	MOVD.P 8(R1),R7
	LSR $7,R6,R8
	FMOVS (R3)(R8<<2),F8
	AND $255,R7,R9
	UBFX $8,R7,$8,R10
	CMP R10,R9
	CSET HI,R11
	BFI $7,R11,$1,R6
	VMOV R7,V9.D[0]
	VDUP R6,V10.B8
	WIDE
	SUM
	BNE wide
	RET
vector:
	MOVHU.P 2(R2),R6
	FMOVD.P 8(R1),F9
	LSR $7,R6,R8
	FMOVS (R3)(R8<<2),F8
	VDUP R6,V10.B8
	// Compare u0 and u1. Only the first lane is used. Rotate it to
	// lane 7 and get the other seven mask bytes from the tag.
	VEXT $1,V9.B8,V9.B8,V11.B8
	VCMHI V11.B8,V9.B8,V12.B8
	VEXT $1,V12.B8,V10.B8,V10.B8
	WIDE
	SUM
	BNE vector
	RET
integer:
	MOVD $0x0102040810204080,R16
digits:
	MOVHU.P 2(R2),R6
	MOVD.P 8(R1),R7
	LSR $7,R6,R8
	MOVWU (R3)(R8<<2),R8
	// Each of seven copies occupies seven bits and cannot overlap.
	// The comparison supplies the final byte's high bit.
	AND $127,R6
	MUL R16,R6
	AND $255,R7,R9
	UBFX $8,R7,$8,R10
	CMP R10,R9
	CSET HI,R11
	ORR R11<<63,R6
	AND $0x8080808080808080,R6
	// Spread the eight packed nibbles into eight bytes.
	ORR R8<<16,R8
	AND $0x0000ffff0000ffff,R8
	ORR R8<<8,R8
	AND $0x00ff00ff00ff00ff,R8
	ORR R8<<4,R8
	AND $0x0f0f0f0f0f0f0f0f,R8
	LSR $7,R6
	ORR R8<<1,R6
	// Combine alternating digits into independent 16-bit lanes.
	AND $0x00ff00ff00ff00ff,R6,R9
	AND $0xff00ff00ff00ff00,R6
	AND $0x00ff00ff00ff00ff,R7,R8
	AND $0xff00ff00ff00ff00,R7
	ORR R7>>8,R6
	ORR R9<<8,R8,R7
	AND $65535,R7,R8
	AND $65535,R6,R9
	UBFX $16,R7,$16,R10
	UBFX $16,R6,$16,R11
	UBFX $32,R7,$16,R12
	UBFX $32,R6,$16,R13
	LSR $48,R7,R14
	LSR $48,R6,R15
	SUM
	BNE digits
	RET
