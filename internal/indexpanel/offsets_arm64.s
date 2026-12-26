//go:build !armprobe && !purego

#include "textflag.h"

// Masks 8,16,...,120 are the nonempty high-nibble heads.
TEXT ·copyUpper(SB),NOSPLIT,$0-16
	MOVD out+0(FP),R0
	MOVD fromMask8+8(FP),R1
	MOVD $5,R2
copy:
	FMOVD.P 64(R1),F0
	FMOVD.P 64(R1),F1
	FMOVD.P 64(R1),F2
	FMOVD.P F0,8(R0)
	FMOVD.P F1,8(R0)
	FMOVD.P F2,8(R0)
	SUBS $1,R2
	BNE copy
	RET

// Replicate the row, retain fixed fields and add a vector of bases.
// Go's MADD R14,R15,R6,R7 computes R14*R6 + R15.
// No lane can overflow its field. The final SADDL widens to int32.
#define EXPAND(top) \
	MOVWU.P 4(R1),R5; LSR $top,R5,R6; ORR R5<<32,R5; \
	AND R13,R5; MADD R14,R15,R6,R7; ADD R5,R7
#define LOAD3 \
	FMOVD (R2)(R8<<3),F0; FMOVD (R2)(R9<<3),F1; FMOVD (R2)(R10<<3),F2
#define FINISH \
	WORD $0x0e620000; VST1.P [V0.S4],16(R0)

TEXT ·strideRows(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD mode+32(FP),R4
	CMP $1,R4
	BEQ nineInit
	BGT fiveInit
	MOVD $0x07f01fc0000fe03f,R13
	MOVD $0x0940250000128094,R14
	MOVD $0x12802500000001a8,R15
seven:
	EXPAND(27)
	AND $4095,R7,R8
	UBFX $13,R7,$12,R9
	UBFX $38,R7,$12,R10
	LSR $52,R7,R11
	LOAD3
	FMOVD (R2)(R11<<3),F3
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	FINISH
	SUBS $1,R3
	BNE seven
	RET
nineInit:
	MOVD $0x7fc000ff803ff,R13
	MOVD $0xa040014080281,R14
	MOVD $0x14080014080001,R15
nine:
	EXPAND(28)
	AND $16383,R7,R8
	UBFX $19,R7,$14,R9
	LSR $42,R7,R10
	LOAD3
	VADD V1.H4,V0.H4,V0.H4
	FINISH
	SUBS $1,R3
	BNE nine
	RET
fiveInit:
	MOVD $0x3e07c007c0f83f,R13
	MOVD $0x620c400c418831,R14
	MOVD $0x18824c018818801,R15
five:
	EXPAND(27)
	AND $2047,R7,R8
	UBFX $11,R7,$11,R9
	UBFX $22,R7,$11,R10
	UBFX $38,R7,$11,R11
	LSR $49,R7,R12
	LOAD3
	FMOVD (R2)(R11<<3),F3
	FMOVD (R2)(R12<<3),F4
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V4.H4,V0.H4,V0.H4
	FINISH
	SUBS $1,R3
	BNE five
	RET

// Two loads cover exactly 10 or 12 bytes. Both layouts have the
// same three ranks, so only the load offsets and shifts change.
#define DIRECT(word,offsetA,offsetB,offsetC) \
	UBFX $offsetA,word,$13,R8; UBFX $offsetB,word,$13,R9; UBFX $offsetC,word,$14,R10; \
	LOAD3; VADD V1.H4,V0.H4,V0.H4; FINISH

TEXT ·rankRows(SB),NOSPLIT,$0-33
	MOVD dst+0(FP),R0
	MOVD codes+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVBU padded+32(FP),R4
	LSR $1,R3,R12
	CBZ R12,tail
	CBNZ R4,pad
tight:
	MOVD 2(R1),R6
	MOVD.P 10(R1),R5
	DIRECT(R5,0,13,26)
	DIRECT(R6,24,37,50)
	SUBS $1,R12
	BNE tight
	B tail
pad:
	MOVD 4(R1),R6
	MOVD.P 12(R1),R5
	DIRECT(R5,0,13,26)
	DIRECT(R6,16,29,42)
	SUBS $1,R12
	BNE pad
tail:
	TBZ $0,R3,done
	MOVWU (R1),R5
	MOVBU 4(R1),R6
	ORR R6<<32,R5
	DIRECT(R5,0,13,26)
done:
	RET
