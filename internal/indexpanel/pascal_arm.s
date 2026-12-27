//go:build arm.6 && !purego && (!armprobe || (colexprobe && pascalprobe))

#include "textflag.h"
#include "shelf_macros_arm.h"

// Write seeds at the far end. Keep the previous prefix in R1, the
// current write cursor in R0, and the pivot for this layer in R11/R12.
// The mask control passes a null adj pointer and needs no pivot sums.
TEXT ·pascalBuildARM(SB),NOSPLIT,$8-28
	MOVW w+0(FP),R0
	MOVW b+4(FP),R2
	MOVW start+20(FP),R4
	ADD R4<<3,R0
	MOVW R0,base-4(SP)
	MOVW R2,R1
	MOVW seeds+16(FP),R4
pseed:
	MOVW.P 4(R1),R5
	SHELFHALF
	MOVM.IA.W [R5,R7],(R0)
	SUB.S $1,R4
	BNE pseed
	MOVW adj+24(FP),R6
	CMP $0,R6
	BEQ pnopivot
	ADD $8,R6
	MOVW $0,R8
	MOVW $0,R9
	MOVM.IA [R8,R9],(R6)
pnopivot:
	MOVW R6,pivots-8(SP)
	MOVW low+8(FP),R3
	MOVW n+12(FP),R14
	CMP $0,R14
	BEQ pbuilt
pcommand:
	MOVHU.P 2(R3),R4
	MOVW R4>>10,R5
	AND $31,R5
	MOVW R5<<2(R2),R5
	SHELFHALF
	TST $0x8000,R4
	MOVW R4<<22,R4
	MOVW R4>>22,R4
	BNE player
	WORD $0xe6155f7b // SSUB16 R5,R5,R11
	WORD $0xe6177f7c // SSUB16 R7,R7,R12
	MOVW R1,R6
pextend:
	MOVM.IA.W (R6),[R8,R9]
	WORD $0xe6188f15 // SADD16 R8,R8,R5
	WORD $0xe6199f17
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R4
	BNE pextend
	SUB.S $1,R14
	BNE pcommand
pbuilt:
	RET
player:
	MOVW base-4(SP),R1
	MOVW w+0(FP),R0
	ADD R4<<3,R0
	MOVW R0,base-4(SP)
	MOVW R5,R11
	MOVW R7,R12
	MOVW pivots-8(SP),R6
	CMP $0,R6
	BEQ plnext
	MOVM.IA.W (R6),[R8,R9]
	WORD $0xe6188f15
	WORD $0xe6199f17
	MOVM.IA [R8,R9],(R6)
	MOVW R6,pivots-8(SP)
plnext:
	SUB.S $1,R14
	BNE pcommand
	RET

// Fold signed bytes into (0,2) and (1,3), then repack once per sum.
#define PSTEP \
	WORD $0xe6888075; WORD $0xe6899475
#define PPACK \
	WORD $0xe6885819; WORD $0xe6897858

// An inverse prefix of width m at level i needs sum(B[0:m])-pivot[i].
// Store the results at adj[8:] in order of first use.
TEXT ·pascalReverseARM(SB),NOSPLIT,$0-16
	MOVW adj+0(FP),R0
	ADD $64,R0,R1
	MOVW rows+8(FP),R2
	MOVW n+12(FP),R3
pback:
	MOVBU.P 1(R2),R4
	AND $7,R4,R6
	ADD R6<<3,R0,R6
	MOVW R4>>3,R4
	MOVW b+4(FP),R11
	MOVW $0,R8
	MOVW $0,R9
prevsum:
	MOVW.P 4(R11),R5
	PSTEP
	SUB.S $1,R4
	BNE prevsum
	PPACK
	MOVM.IA (R6),[R8,R9]
	WORD $0xe6155f78
	WORD $0xe6177f79
	MOVM.IA.W [R5,R7],(R1)
	SUB.S $1,R3
	BNE pback
	RET

// R0 is dst, R1 walks output commands, R2 addresses the current
// interval. R14 counts runs. The two paths meet at pcommon with
// the offset in R8/R9, packed as two adjacent halfword pairs.
TEXT ·pascalOutputARM(SB),NOSPLIT,$4-32
	MOVW dst+0(FP),R0
	MOVW ops+20(FP),R1
	MOVW n+28(FP),R14
	MOVW first+24(FP),R4
	MOVW R4,cursor-4(SP)
pout:
	MOVW.P 4(R1),R3
	MOVW w+8(FP),R2
	MOVW R3<<14,R4
	MOVW R4>>22,R4
	ADD R4<<3,R2
	MOVW cursor-4(SP),R4
	CMP $0,R4
	BNE pmask
	MOVW stack+16(FP),R12
	AND.S $7,R3,R4
	BEQ proot
	ADD R4<<3,R12
	AND $248,R3,R4
	MOVW b+4(FP),R5
	MOVW R4>>1(R5),R5
	SHELFHALF
	MOVM.DB (R12),[R8,R9]
	WORD $0xe6188f15
	WORD $0xe6199f17
	B pfix
proot:
	MOVW $0,R8
	MOVW $0,R9
pfix:
	MOVM.IA [R8,R9],(R12)
	MOVW adj+12(FP),R5
	MOVW R3>>28,R6
	ADD R6<<3,R5
	MOVM.IA (R5),[R6,R7]
	WORD $0xe6188f16
	WORD $0xe6199f17
	B pcommon
pmask:
	MOVW.P 4(R4),R6
	MOVW R4,cursor-4(SP)
	MOVW b+4(FP),R11
	MOVW $0,R8
	MOVW $0,R9
pmasksum:
	CLZ R6,R4
	RSB $31,R4,R4
	MOVW R4<<2(R11),R5
	PSTEP
	MOVW $1,R5
	BIC.S R5<<R4,R6
	BNE pmasksum
	PPACK
	TST $0x80000000,R3
	BNE pmaskrev
	MOVM.IA (R2),[R8,R9]
	WORD $0xe6158f78
	WORD $0xe6179f79
	B pcommon
pmaskrev:
	MOVW R3<<4,R4
	MOVW R4>>22,R4
	ADD R4<<3,R2,R4
	MOVM.DB (R4),[R8,R9]
	WORD $0xe6188f15
	WORD $0xe6199f17
pcommon:
	TST $0x80000000,R3
	MOVW R3<<4,R3
	MOVW R3>>22,R3
	BNE preversed
	WORD $0xe6bfb079 // SXTH R11,R9
	MOVW R9->16,R12
	MOVW R8->16,R9
	WORD $0xe6bf8078
	SUB.S $4,R3
	BLT ptail
pfour:
	SHELFADD
	SHELFADD
	SHELFADD
	SHELFADD
	SUB.S $4,R3
	BGE pfour
ptail:
	ADD.S $4,R3
	BEQ pnext
pone:
	SHELFADD
	SUB.S $1,R3
	BNE pone
pnext:
	SUB.S $1,R14
	BNE pout
	RET
preversed:
	ADD R3<<3,R2
pminus:
	MOVM.DB.W (R2),[R5,R7]
	SHELFSUB
	SUB.S $1,R3
	BNE pminus
	B pnext
