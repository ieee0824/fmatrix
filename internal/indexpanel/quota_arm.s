//go:build arm.6 && armprobe && quotaprobe && !purego

#include "textflag.h"

// R8 and R9 contain signed halfword sums for lanes (0,2) and (1,3).
// Load a row of B via LDR R5,[R1,R5,LSL #2]. SXTAB16 rotates the
// second copy by 8 to add bytes 1 and 3 independently.
#define SINGLE \
	WORD $0xe7915105; WORD $0xe6888075; WORD $0xe6899475
#define BYTE \
	MOVBU.P 1(R2), R5; SINGLE
#define FOUR \
	BYTE; BYTE; BYTE; BYTE
#define OUTPUT \
	WORD $0xe6bf4078; WORD $0xe6bf5079; \
	MOVW R8->16, R6; MOVW R9->16, R7; \
	MOVM.IA.W [R4-R7], (R0)

TEXT ·unrolled16(SB),NOSPLIT,$0-16
	MOVW dst+0(FP), R0
	MOVW b+4(FP), R1
	MOVW cols+8(FP), R2
	MOVW rows+12(FP), R3
direct:
	MOVBU.P 1(R2), R5
	WORD $0xe7915105
	WORD $0xe68f8075 // SXTB16 R8,R5
	WORD $0xe68f9475 // SXTB16 R9,R5,ROR #8
	BYTE
	BYTE
	BYTE
	FOUR
	FOUR
	FOUR
	OUTPUT
	SUB.S $1, R3
	BNE direct
	RET

// Add one packed right row to all rows of the current left run.
// Advance width by one for a triangle, by zero for a rectangle.
#define EMIT \
	MOVW.P 4(R11), R5; WORD $0xe6886075; WORD $0xe6897475; \
	MOVM.IA.W [R6,R7], (R0)

TEXT ·quotaFill(SB),NOSPLIT,$0-24
	MOVW out+0(FP), R0
	MOVW x+4(FP), R1
	MOVW y+8(FP), R2
	MOVW rows+12(FP), R3
	MOVW width+16(FP), R4
outer:
	MOVW.P 4(R2), R5
	WORD $0xe68f8075
	WORD $0xe68f9475
	MOVW R1, R11
	MOVW R4, R12
	TST $1, R12
	BEQ even
	EMIT
	SUB.S $1, R12
	BEQ advance
even:
	EMIT
	EMIT
	SUB.S $2, R12
	BNE even
advance:
	MOVW step+20(FP), R5
	ADD R5, R4
	SUB.S $1, R3
	BNE outer
	RET

// A doubleword contains four signed sums. Both operands use the
// interleaved order above. LDRD R6,R7,[R3,R5] followed by two SADD16.
#define PAIR \
	WORD $0xe18360d5; WORD $0xe6188f16; WORD $0xe6199f17
#define TWO \
	AND R4>>7, R11, R5; PAIR; \
	AND R4>>18, R11, R5; PAIR
#define FIRST \
	MOVW.P 4(R2), R4; AND R4<<3, R12, R5; \
	WORD $0xe18380d5; TWO
#define MIXED \
	MOVW.P 4(R2), R4; AND R4<<3, R11, R5; PAIR; \
	MOVW R4>>11, R5; AND $127, R5; SINGLE; \
	MOVW R4>>18, R5; AND $127, R5; SINGLE; \
	MOVW R4>>25, R5; SINGLE

// The nonempty frame preserves LR. Use R14 for the row count.
TEXT ·quotaRows(SB),NOSPLIT,$4-24
	MOVW dst+0(FP), R0
	MOVW b+4(FP), R1
	MOVW codes+8(FP), R2
	MOVW table+12(FP), R3
	MOVW rows+16(FP), R14
	MOVW $0x3ff8, R11
	MOVW $0x1ff8, R12
	MOVW pairs+20(FP), R4
	CMP $5, R4
	BEQ five
six:
	FIRST
	MOVW.P 4(R2), R4
	AND R4<<3, R12, R5
	PAIR
	TWO
	FOUR
	OUTPUT
	SUB.S $1, R14
	BNE six
	RET
five:
	FIRST
	MIXED
	MIXED
	OUTPUT
	SUB.S $1, R14
	BNE five
	RET
