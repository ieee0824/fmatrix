//go:build !armprobe && !purego

#include "textflag.h"

// Each descriptor is x and x+d. The replicated tail of the right
// operand makes both vector ranges contiguous, including wraparound.
#define ADDR \
	MOVHU.P 2(R2),R8; AND $255,R8,R9; LSR $8,R8; \
	ADD R9<<2,R1,R3; ADD R8<<2,R1,R4
#define FIRST \
	WORD $0x0e240008; WORD $0x4e240009
#define SECOND \
	WORD $0x0e25002a; WORD $0x4e25002b
#define FOUR \
	ADDR; VLD1 (R3),[V0.B16]; VLD1 (R4),[V4.B16]; FIRST; \
	VST1.P [V8.H8,V9.H8],32(R0)
#define EIGHT \
	ADDR; VLD1 (R3),[V0.B16,V1.B16]; VLD1 (R4),[V4.B16,V5.B16]; FIRST; SECOND; \
	VST1.P [V8.H8,V9.H8,V10.H8,V11.H8],64(R0)
TEXT ·fragmentFill(SB),NOSPLIT,$0-41
	MOVD out+0(FP),R0
	MOVD ext+8(FP),R1
	MOVD starts+16(FP),R2
	MOVD count+24(FP),R5
	MOVD width+32(FP),R6
	CMP $4,R6
	BEQ four
	CMP $8,R6
	BEQ eight
sixteen:
	ADDR
	VLD1 (R3),[V0.B16,V1.B16,V2.B16,V3.B16]
	VLD1 (R4),[V4.B16,V5.B16,V6.B16,V7.B16]
	FIRST
	SECOND
	WORD $0x0e26004c
	WORD $0x4e26004d
	WORD $0x0e27006e
	WORD $0x4e27006f
	VST1.P [V8.H8,V9.H8,V10.H8,V11.H8],64(R0)
	VST1.P [V12.H8,V13.H8,V14.H8,V15.H8],64(R0)
	SUBS $1,R5
	BNE sixteen
	B finish
four:
	TBZ $0,R5,fourpairs
	FOUR
	SUBS $1,R5
	BEQ finish
fourpairs:
	FOUR
	FOUR
	SUBS $2,R5
	BNE fourpairs
	B finish
eight:
	TBZ $0,R5,eightpairs
	EIGHT
	SUBS $1,R5
	BEQ finish
eightpairs:
	EIGHT
	EIGHT
	SUBS $2,R5
	BNE eightpairs
finish:
	MOVBU last+40(FP),R7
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
