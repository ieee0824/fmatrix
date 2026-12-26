//go:build !armprobe && !purego

#include "textflag.h"

// B has four signed bytes per position. Load 16 explicit positions.
// Widen before adding even the first two terms (-128 + -128).
#define GET4(a,b,c,d) \
	MOVBU a(R2), R6; MOVBU b(R2), R7; MOVBU c(R2), R8; MOVBU d(R2), R9; \
	FMOVS (R1)(R6<<2), F16; FMOVS (R1)(R7<<2), F17; \
	FMOVS (R1)(R8<<2), F18; FMOVS (R1)(R9<<2), F19

#define FINISH \
	VSXTL V0.H4, V0.S4; VST1.P [V0.S4], 16(R0); SUBS $1, R17

TEXT ·unrolled16(SB),NOSPLIT,$0-32
	MOVD dst+0(FP), R0
	MOVD b+8(FP), R1
	MOVD cols+16(FP), R2
	MOVD rows+24(FP), R17
direct:
	GET4(0,1,2,3)
	WORD $0x0e310200 // SADDL V0.8H,V16.8B,V17.8B
	WORD $0x0e330241 // SADDL V1.8H,V18.8B,V19.8B
	GET4(4,5,6,7)
	WORD $0x0e310202 // SADDL V2.8H,V16.8B,V17.8B
	WORD $0x0e330243 // SADDL V3.8H,V18.8B,V19.8B
	GET4(8,9,10,11)
	WORD $0x0e301000 // SADDW V0.8H,V0.8H,V16.8B
	WORD $0x0e311021
	WORD $0x0e321042
	WORD $0x0e331063
	GET4(12,13,14,15)
	ADD $16, R2
	WORD $0x0e301000
	WORD $0x0e311021
	WORD $0x0e321042
	WORD $0x0e331063
	VADD V1.H4, V0.H4, V0.H4
	VADD V3.H4, V2.H4, V2.H4
	VADD V2.H4, V0.H4, V0.H4
	FINISH
	BNE direct
	RET

// Each complete vector produces four entries of four signed halfwords.
// The two-bit tail never fetches data beyond the end of the right matrix.
TEXT ·quotaFill(SB),NOSPLIT,$0-48
	MOVD out+0(FP), R0
	MOVD x+8(FP), R1
	MOVD y+16(FP), R2
	MOVD rows+24(FP), R3
	MOVD width+32(FP), R4
	MOVD step+40(FP), R5
outer:
	VLD1R.P 4(R2), [V0.S4]
	MOVD R1, R6
	SUBS $4, R4, R7
	BLT tail
four:
	VLD1.P 16(R6), [V1.B16]
	WORD $0x0e200022 // SADDL V2.8H,V1.8B,V0.8B
	WORD $0x4e200023 // SADDL2 V3.8H,V1.16B,V0.16B
	VST1.P [V2.H8,V3.H8], 32(R0)
	SUBS $4, R7
	BGE four
tail:
	TBZ $1, R4, one
	FMOVD.P 8(R6), F1
	WORD $0x0e200022
	VST1.P [V2.H8], 16(R0)
one:
	TBZ $0, R4, advance
	FMOVS (R6), F1
	WORD $0x0e200022
	FMOVD.P F2, 8(R0)
advance:
	ADD R5, R4
	SUBS $1, R3
	BNE outer
	RET

// Each row is three aligned 32-bit words. The six inputs to REDUCE
// are either pair-table entries or two widened singles. The four
// additional singles are folded into V0..V3 using SADDW.
#define FIRST \
	LDPW 4(R2), (R5,R6); MOVWU.P 12(R2), R4; \
	AND $1023,R4,R7; UBFX $10,R4,$11,R8; LSRW $21,R4,R9; \
	FMOVD (R3)(R7<<3), F0; FMOVD (R3)(R8<<3), F1; FMOVD (R3)(R9<<3), F2
#define REDUCE \
	WORD $0x0e261000; WORD $0x0e271021; WORD $0x0e281042; WORD $0x0e291063; \
	VADD V1.H4, V0.H4, V0.H4; VADD V3.H4, V2.H4, V2.H4; \
	VADD V5.H4, V4.H4, V4.H4; VADD V2.H4, V0.H4, V0.H4; \
	VADD V4.H4, V0.H4, V0.H4; FINISH

TEXT ·quotaRows(SB),NOSPLIT,$0-48
	MOVD dst+0(FP), R0
	MOVD b+8(FP), R1
	MOVD codes+16(FP), R2
	MOVD table+24(FP), R3
	MOVD rows+32(FP), R17
	MOVD pairs+40(FP), R4
	CMP $5, R4
	BEQ five
six:
	FIRST
	AND $1023,R5,R10
	UBFX $10,R5,$11,R11
	LSRW $21,R5,R12
	FMOVD (R3)(R10<<3), F3
	FMOVD (R3)(R11<<3), F4
	FMOVD (R3)(R12<<3), F5
	AND $255,R6,R13
	UBFX $8,R6,$8,R14
	UBFX $16,R6,$8,R15
	LSRW $24,R6,R16
	FMOVS (R1)(R13<<2), F6
	FMOVS (R1)(R14<<2), F7
	FMOVS (R1)(R15<<2), F8
	FMOVS (R1)(R16<<2), F9
	REDUCE
	BNE six
	RET
five:
	FIRST
	AND $2047,R5,R10
	AND $2047,R6,R11
	FMOVD (R3)(R10<<3), F3
	FMOVD (R3)(R11<<3), F4
	UBFX $11,R5,$7,R12
	UBFX $18,R5,$7,R13
	LSRW $25,R5,R14
	UBFX $11,R6,$7,R15
	UBFX $18,R6,$7,R16
	LSRW $25,R6,R4
	FMOVS (R1)(R12<<2), F6
	FMOVS (R1)(R13<<2), F7
	FMOVS (R1)(R14<<2), F8
	FMOVS (R1)(R15<<2), F9
	FMOVS (R1)(R16<<2), F10
	FMOVS (R1)(R4<<2), F11
	WORD $0x0e2b0145 // SADDL V5.8H,V10.8B,V11.8B
	REDUCE
	BNE five
	RET
