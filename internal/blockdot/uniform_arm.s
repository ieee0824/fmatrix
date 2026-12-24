//go:build arm.6 && !purego

#include "textflag.h"

// Add 8 modulo 256 within each byte (UADD8). OR *before* combining
// nibbles so that any invalid upper bit survives the whole scan.
TEXT ·packRuns(SB),NOSPLIT|NOFRAME,$0-16
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW groups+8(FP), R2
	MOVW $0x08080808, R3
	MOVW $0, R5
pack:
	MOVM.IA.W (R0), [R6-R9]
	WORD $0xe6566f93 // UADD8 R6,R6,R3
	WORD $0xe6577f93 // UADD8 R7,R7,R3
	WORD $0xe6588f93 // UADD8 R8,R8,R3
	WORD $0xe6599f93 // UADD8 R9,R9,R3
	ORR R6, R5
	ORR R7, R5
	ORR R8, R5
	ORR R9, R5
	ORR R7<<4, R6
	ORR R9<<4, R8
	MOVM.IA.W [R6,R8], (R1)
	SUB.S $1, R2
	BNE pack
	MOVW R5, ret+12(FP)
	RET

#define PACKRIGHT \
	MOVM.IA.W (R0), [R4,R11]; \
	WORD $0xe68f6074; \
	WORD $0xe68f707b; \
	WORD $0xe68f8474; \
	WORD $0xe68f947b; \
	MOVM.IA.W [R6-R9], (R1)

// SXTB16 with rotations 0 and 8. SMLAD with two ones also sums
// the result when an origin correction is needed.
TEXT ·rightSum(SB),NOSPLIT|NOFRAME,$0-16
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW groups+8(FP), R2
	MOVW $0x00010001, R3
	MOVW $0, R5
rightsum:
	PACKRIGHT
	WORD $0xe7055316
	WORD $0xe7055317
	WORD $0xe7055318
	WORD $0xe7055319
	SUB.S $1, R2
	BNE rightsum
	MOVW R5, ret+12(FP)
	RET

TEXT ·rightPlain(SB),NOSPLIT|NOFRAME,$0-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW groups+8(FP), R2
rightplain:
	PACKRIGHT
	SUB.S $1, R2
	BNE rightplain
	RET

#define MAC6 WORD $0xe705561c
#define MAC7 WORD $0xe705571c
#define MAC8 WORD $0xe705581c
#define MAC9 WORD $0xe705591c
#define F(v) \
	MOVM.IA.W (R2), [R6-R9]; \
	AND v, R14, R12; \
	MAC6; \
	AND v>>4, R14, R12; \
	MAC7; \
	AND v>>8, R14, R12; \
	MAC8; \
	AND v>>12, R14, R12; \
	MAC9
#define NIBBLES32 \
	MOVM.IA.W (R0), [R1,R3,R4,R11]; \
	F(R1); F(R3); F(R4); F(R11)

// A nonzero frame saves LR. Four left words per LDM leave no
// general register for the limit, so reload it once every 64 values.
TEXT ·uniformRow(SB),NOSPLIT,$4-20
	MOVW a+0(FP), R0
	MOVW right+4(FP), R2
	MOVW blocks+8(FP), R3
	ADD R3<<5, R0, R3
	MOVW R3, limit-4(SP)
	MOVW correction+12(FP), R5
	MOVW $0x000f000f, R14
nibbles:
	NIBBLES32
	NIBBLES32
	MOVW limit-4(SP), R3
	CMP R3, R0
	BNE nibbles
	MOVW R5, ret+16(FP)
	RET

// Two natural-order words per eight-term group. The two SXTB16
// rotations read positions 0,2 and 1,3 of each word.
#define NATURAL16 \
	MOVM.IA.W (R0), [R1,R3,R4,R11]; \
	MOVM.IA.W (R2), [R6-R9]; \
	WORD $0xe68fc071; MAC6; \
	WORD $0xe68fc073; MAC7; \
	WORD $0xe68fc471; MAC8; \
	WORD $0xe68fc473; MAC9; \
	MOVM.IA.W (R2), [R6-R9]; \
	WORD $0xe68fc074; MAC6; \
	WORD $0xe68fc07b; MAC7; \
	WORD $0xe68fc474; MAC8; \
	WORD $0xe68fc47b; MAC9

TEXT ·naturalRow(SB),NOSPLIT,$4-16
	MOVW a+0(FP), R0
	MOVW right+4(FP), R2
	MOVW blocks+8(FP), R14
	MOVW $0, R5
natural:
	NATURAL16
	NATURAL16
	NATURAL16
	NATURAL16
	SUB.S $1, R14
	BNE natural
	MOVW R5, ret+12(FP)
	RET


// Each block contributes one bit, from most to least significant.
// For any signed bytes the reduction is zero iff all entries are zero.
#define LOADOR \
	MOVM.IA.W (R0), [R4-R9,R11,R12]; \
	ORR R5, R4; ORR R7, R6; ORR R9, R8; ORR R12, R11; \
	ORR R6, R4; ORR R11, R8; ORR R8, R4

TEXT ·scanMask(SB),NOSPLIT,$4-12
	MOVW src+0(FP), R0
	MOVW n+4(FP), R1
	MOVW $0, R2
	MOVW $0x80000000, R3
scan:
	LOADOR
	MOVW R4, R14
	LOADOR
	ORR.S R4, R14
	ORR.NE R3, R2
	MOVW R3>>1, R3
	SUB.S $1, R1
	BNE scan
	MOVW R2, ret+8(FP)
	RET

// These groups are nonempty. Clear one leading bit, load the matching
// right block and advance in the compact arrays without a popcount.
#define NEXT(M,arg) \
	CLZ M, R6; \
	MOVW $0x80000000, R7; \
	BIC R7>>R6, M; \
	MOVW arg, R2; \
	ADD R6<<7, R2

TEXT ·viewGroup(SB),NOSPLIT,$4-16
	MOVW mask+8(FP), R14
	MOVW $0, R5
view:
	NEXT(R14,right+4(FP))
	MOVW a+0(FP), R0
	ADD R6<<6, R0
	NATURAL16
	NATURAL16
	NATURAL16
	NATURAL16
	CMP $0, R14
	BNE view
	MOVW R5, ret+12(FP)
	RET

TEXT ·bytesGroup(SB),NOSPLIT,$4-20
	MOVW a+0(FP), R0
	MOVW mask+8(FP), R14
	MOVW $0, R5
bytes:
	NEXT(R14,right+4(FP))
	NATURAL16
	NATURAL16
	NATURAL16
	NATURAL16
	CMP $0, R14
	BNE bytes
	MOVW R5, sum+12(FP)
	MOVW a+0(FP), R1
	SUB R1, R0
	MOVW R0, advance+16(FP)
	RET

TEXT ·signedGroup(SB),NOSPLIT,$4-24
	MOVW a+0(FP), R0
	MOVW mask+12(FP), R1
	MOVW $0x000f000f, R14
	MOVW $0, R5
signed:
	NEXT(R1,right+4(FP))
	MOVW R1, pending-4(SP)
	MOVW bias+8(FP), R7
	MOVW R6<<2(R7), R7
	ADD R7, R5
	NIBBLES32
	NIBBLES32
	MOVW pending-4(SP), R1
	CMP $0, R1
	BNE signed
	MOVW R5, sum+16(FP)
	MOVW a+0(FP), R1
	SUB R1, R0
	MOVW R0>>2, R0
	MOVW R0, advance+20(FP)
	RET
