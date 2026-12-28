//go:build arm.6 && !purego && (!armprobe || escapeprobe && tritprobe && code16probe && statesprobe)

#include "textflag.h"

// R0 next dst, R1 aligned low cursor, R2 current table base,
// R3 high cursor, R4 rows remaining, R5 tag or dense mask,
// R6:R7 table value, R8:R9 sums in 02/13 order. Preserve g and save LR.
#define ACCUM WORD $0xe6188f16; WORD $0xe6199f17
#define ONE MOVBU.W -1(R3),R12; SLL $3,R12,R12; WORD $0xe18260dc; ACCUM
#define TWO ONE; ONE
#define FOUR TWO; TWO
#define EIGHT FOUR; FOUR
#define SIXTEEN EIGHT; EIGHT

// The high cursor points one byte above the next byte. The top pair is
// never 11 in an exception. A short direct tag is 192+31-t. A parent
// tag is 224+31-t for t>0, or exactly 224 to copy four words unchanged.
TEXT ·tritEscapeARM(SB),NOSPLIT,$4-20
	MOVW $dst+0(FP),R5
	MOVM.IA (R5),[R0-R4]
	ADD R1,R3
row:
	MOVBU.W -1(R3),R5
	SUB.S $224,R5
	BHS parent
	ADD.S $32,R5
	BLO dense
	MOVW $0,R8
	MOVW $0,R9
jump:
	ADD R5<<2,R5
	WORD $0xe08ff105 // ADD PC,PC,R5,LSL #2. Each ID costs 20 bytes.
	WORD $0xe1a00000 // not executed
	SIXTEEN; EIGHT; FOUR; TWO; ONE
emit:
	WORD $0xe6bf6078 // SXTH R6,R8
	WORD $0xe6bf7079 // SXTH R7,R9
	MOVW R8->16,R8
	MOVW R9->16,R9
store:
	MOVM.IA.W [R6-R9],(R0)
	SUB.S $1,R4
	BNE row
	RET
parent:
	// No instruction here changes Z until after the zero-delta branch.
	MOVBU.W -1(R3),R11
	SUB R11<<4,R0,R11
	MOVM.DB (R11),[R6-R9]
	BEQ store
	WORD $0xe6868818 // PKHBT R8,R6,R8,LSL #16
	WORD $0xe6879819 // PKHBT R9,R7,R9,LSL #16
	B jump

// Within a word the first signed ID is bit 31. Read every set bit once.
// The register-controlled BICS fills the gap between LDRD and its users.
#define READBIT(loop,next) \
	CMP $0,R5; BEQ next; \
loop: CLZ R5,R12; SLL $3,R12,R14; WORD $0xe18260de; \
	BIC.S R11>>R12,R5,R5; ACCUM; BNE loop; \
next: ADD $256,R2
#define MORE(loop,next) MOVW.P 4(R1),R5; READBIT(loop,next)
#define READBYTE MOVBU.W -1(R3),R12; ORR R5<<8,R12,R5

dense:
	ADD $192,R5
	READBYTE; READBYTE; READBYTE
	MOVW $0,R8
	MOVW $0,R9
	MOVW $0x80000000,R11
	READBIT(bits0,done0)
	MORE(bits1,done1)
	MORE(bits2,done2)
	MORE(bits3,done3)
	MORE(bits4,done4)
	MORE(bits5,done5)
	MORE(bits6,done6)
	MOVW.P 4(R1),R5
	CMP $0,R5
	BEQ done7
bits7:
	CLZ R5,R12
	SLL $3,R12,R14
	WORD $0xe18260de
	BIC.S R11>>R12,R5,R5
	ACCUM
	BNE bits7
done7:
	SUB $1792,R2
	B emit
