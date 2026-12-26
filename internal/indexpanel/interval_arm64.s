//go:build !armprobe && !purego

#include "textflag.h"

// [x:7, y:7, keep-1:2]. Load both contiguous vectors and write four
// results. The next iteration reuses memory from the first dead slot.
#define INTERVAL \
	MOVHU.P 2(R2),R8; AND $127,R8,R9; UBFX $7,R8,$7,R10; \
	ADD R9<<2,R1,R3; ADD R10<<2,R1,R4; LSR $14,R8,R11; \
	VLD1 (R3),[V0.B16]; VLD1 (R4),[V4.B16]; \
	WORD $0x0e240008; WORD $0x4e240009; \
	VST1 [V8.H8,V9.H8],(R0); ADD $8,R0; ADD R11<<3,R0

TEXT ·overlapFill(SB),NOSPLIT,$0-33
	MOVD out+0(FP), R0
	MOVD ext+8(FP), R1
	MOVD starts+16(FP), R2
	MOVD count+24(FP), R5
	TBZ $0,R5,pairs
	INTERVAL
	SUBS $1,R5
	BEQ finish
pairs:
	INTERVAL
	INTERVAL
	SUBS $2,R5
	BNE pairs
finish:
	MOVBU last+32(FP),R7
	CBZ R7,done
	ADD $228,R1,R2
	MOVD $16,R6
even:
	VLD2.P 32(R1),[V0.S4,V1.S4]
	VLD2.P 32(R2),[V4.S4,V5.S4]
	WORD $0x0e200082
	WORD $0x4e200083
	VST1.P [V2.H8,V3.H8],32(R0)
	SUBS $1,R6
	BNE even
done:
	RET
