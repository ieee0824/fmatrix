//go:build !armprobe && !purego

#include "textflag.h"

// Four indices start at 0,12,26,38. The high-digit lookup and
// window load can start while the integer unit expands low digits.
#define TAKE \
	MOVWU.P 4(R1),R5; AND $127,R5,R6; UBFX $7,R5,$9,R7; \
	MOVD (R3)(R7<<3),R8; FMOVD (R16)(R6<<3),F0; \
	LSR $16,R5,R9; MUL R12,R9,R9; MUL R11,R6,R6
#define SUBTRACT \
	AND $2047,R8,R5; UBFX $12,R8,$11,R6; UBFX $26,R8,$11,R7; UBFX $38,R8,$11,R8; \
	FMOVD (R2)(R5<<3),F1; FMOVD (R2)(R6<<3),F2; \
	FMOVD (R2)(R7<<3),F3; FMOVD (R2)(R8<<3),F4; \
	VADD V2.H4,V1.H4,V1.H4; VADD V4.H4,V3.H4,V3.H4; \
	VADD V3.H4,V1.H4,V1.H4; WORD $0x0e612000; VST1.P [V0.S4],16(R0); SUBS $1,R4

TEXT ·zipRows(SB),NOSPLIT,$0-41
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD high+24(FP),R3
	MOVD rows+32(FP),R4
	MOVBU carry+40(FP),R5
	ADD $15360,R2,R16
	MOVD $0x4004001001,R11
	MOVD $0x100010001,R12
	CBNZ R5,carryInit
	MOVD $0xc0cc0c303303,R13
	MOVD $0x1fc1fc07f07f,R14
	MOVD $0x3c03c00f00f00,R15
normal:
	TAKE
	AND R13,R9
	ADD R9,R6
	ADD R6,R8
	AND R14,R8,R9
	AND R15,R8
	ORR R8>>1,R9,R8
	SUBTRACT
	BNE normal
	RET
carryInit:
	MOVD $0xc00c003003,R13
	MOVD $0xc00c00300300,R14
	SUB $1024,R2
carryLoop:
	TAKE
	AND R13,R9,R10
	AND R14,R9
	ORR R9>>1,R10,R9
	ADD R9,R6
	ADD R6,R8
	SUBTRACT
	BNE carryLoop
	RET
