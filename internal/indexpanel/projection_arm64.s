//go:build !armprobe && !purego

#include "textflag.h"

// All lane additions wrap at 16 bits. Sign extension is valid only
// AFTER the final wrapping addition, including for two groups.
#define FIRST \
	MOVWU.P 4(R1),R8; AND R19,R8,R9; FMOVD (R2)(R9<<3),F0
#define MIDDLE(off,mask,base,idx,f) \
	LSR off,R8,idx; AND mask,idx,idx; FMOVD (base)(idx<<3),f
#define LAST(off,base,idx,f) \
	LSR off,R8,idx; FMOVD (base)(idx<<3),f
#define DONE \
	VSXTL V0.H4,V0.S4; VST1.P [V0.S4],16(R0); SUBS $1,R3

TEXT ·projectionRows(SB),NOSPLIT,$0-56
	MOVD dst+0(FP),R0
	MOVD words+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD groups+32(FP),R9
	MOVD starts+40(FP),R10
	MOVD widths+48(FP),R11
	CMP $1,R9
	BEQ groupOne
	MOVD $1,R12
	MOVD 8(R10),R4
	ADD R4<<3,R2,R4
	MOVD (R11),R14
	LSL R14,R12,R19
	SUB $1,R19
	CMP $2,R9
	BEQ groupTwo
	MOVD 16(R10),R5
	ADD R5<<3,R2,R5
	MOVD 8(R11),R15
	LSL R15,R12,R20
	SUB $1,R20
	ADD R14,R15,R15
	CMP $3,R9
	BEQ groupThree
	MOVD 24(R10),R6
	ADD R6<<3,R2,R6
	MOVD 16(R11),R16
	LSL R16,R12,R21
	SUB $1,R21
	ADD R15,R16,R16
	CMP $4,R9
	BEQ groupFour
	MOVD 32(R10),R7
	ADD R7<<3,R2,R7
	MOVD 24(R11),R17
	LSL R17,R12,R22
	SUB $1,R22
	ADD R16,R17,R17
groupFive:
	FIRST
	MIDDLE(R14,R20,R4,R10,F1)
	MIDDLE(R15,R21,R5,R11,F2)
	MIDDLE(R16,R22,R6,R12,F3)
	LAST(R17,R7,R13,F4)
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V4.H4,V0.H4,V0.H4
	VADD V2.H4,V0.H4,V0.H4
	DONE
	BNE groupFive
	RET
groupFour:
	FIRST
	MIDDLE(R14,R20,R4,R10,F1)
	MIDDLE(R15,R21,R5,R11,F2)
	LAST(R16,R6,R12,F3)
	VADD V1.H4,V0.H4,V0.H4
	VADD V3.H4,V2.H4,V2.H4
	VADD V2.H4,V0.H4,V0.H4
	DONE
	BNE groupFour
	RET
groupThree:
	FIRST
	MIDDLE(R14,R20,R4,R10,F1)
	LAST(R15,R5,R11,F2)
	VADD V1.H4,V0.H4,V0.H4
	VADD V2.H4,V0.H4,V0.H4
	DONE
	BNE groupThree
	RET
groupTwo:
	FIRST
	LAST(R14,R4,R10,F1)
	VADD V1.H4,V0.H4,V0.H4
	DONE
	BNE groupTwo
	RET
groupOne:
	MOVWU.P 4(R1),R8
	FMOVD (R2)(R8<<3),F0
	DONE
	BNE groupOne
	RET
