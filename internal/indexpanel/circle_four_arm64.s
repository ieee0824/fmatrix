//go:build !armprobe && !purego

#include "textflag.h"

// The two low bytes for quartet position j occupy halfword j.
// COMPACT remaps CA (10) to the third bank. OVERLAP gets both
// addresses independently by sharing one bit of a 16-bit tag.
#define COMPACT \
	LSR $8,R6,R8; AND $255,R6,R9; BIC R8,R9,R10; \
	AND $128,R10; ADD R10,R9
#define OVERLAP \
	LSR $8,R6,R8; AND $511,R6,R9
#define SMALL \
	FMOVS (R3)(R9<<2),F8; FMOVS (R3)(R8<<2),F9; \
	VZIP1 V9.B8,V8.B8,V8.B8; VZIP1 V8.B16,V10.B16,V11.B16; \
	VMOV V11.D[0],R6; VMOV V11.D[1],R7; \
	AND $65535,R6,R8; UBFX $16,R6,$16,R9; UBFX $32,R6,$16,R10; LSR $48,R6,R11; \
	AND $65535,R7,R12; UBFX $16,R7,$16,R13; UBFX $32,R7,$16,R14; LSR $48,R7,R15
#define LARGE \
	MOVD (R16)(R9<<3),R10; MOVD (R16)(R8<<3),R11; \
	AND $0x00ff00ff00ff00ff,R7,R6; AND $0xff00ff00ff00ff00,R7; \
	ORR R10,R6; ORR R7>>8,R11,R7; \
	AND $65535,R6,R8; AND $65535,R7,R9; \
	UBFX $16,R6,$16,R10; UBFX $16,R7,$16,R11; \
	UBFX $32,R6,$16,R12; UBFX $32,R7,$16,R13; \
	LSR $48,R6,R14; LSR $48,R7,R15
#define SUM \
	FMOVD (R4)(R8<<3),F0; FMOVD (R4)(R9<<3),F1; \
	FMOVD (R4)(R10<<3),F2; FMOVD (R4)(R11<<3),F3; \
	FMOVD (R4)(R12<<3),F4; FMOVD (R4)(R13<<3),F5; \
	FMOVD (R4)(R14<<3),F6; FMOVD (R4)(R15<<3),F7; \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; \
	VADD V5.H4,V4.H4,V4.H4; VADD V7.H4,V6.H4,V6.H4; \
	VADD V2.H4,V0.H4,V0.H4; VADD V6.H4,V4.H4,V4.H4; \
	WORD $0x0e640000; VST1.P [V0.S4],16(R0); SUBS $1,R5

TEXT ·circleFourRows(SB),NOSPLIT,$0-64
	MOVD dst+0(FP),R0
	MOVD low+8(FP),R1
	MOVD tags+16(FP),R2
	MOVD high+24(FP),R3
	MOVD wide+32(FP),R16
	MOVD table+40(FP),R4
	MOVD rows+48(FP),R5
	MOVD layout+56(FP),R6
	CBNZ R16,integer
	CBNZ R6,shared
plain:
	MOVHU.P 2(R2),R6
	FMOVD.P 8(R1),F10
	COMPACT
	SMALL
	SUM
	BNE plain
	RET
shared:
	MOVHU.P 2(R2),R6
	FMOVD.P 8(R1),F10
	OVERLAP
	SMALL
	SUM
	BNE shared
	RET
integer:
	CBNZ R6,split
expanded:
	MOVHU.P 2(R2),R6
	MOVD.P 8(R1),R7
	COMPACT
	LARGE
	SUM
	BNE expanded
	RET
split:
	MOVHU.P 2(R2),R6
	MOVD.P 8(R1),R7
	OVERLAP
	LARGE
	SUM
	BNE split
	RET
