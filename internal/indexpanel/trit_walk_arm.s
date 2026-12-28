//go:build arm.6 && !purego && (!armprobe || walkprobe)

#include "textflag.h"

// Four signed inputs in R2:R3, R4:R5, R6:R7, R8:R9. A reflected 9-by-9
// traversal changes exactly one coefficient by one at each step. U is the
// even ordinal in R1,R11 and V the odd one in R12,R14. Write two entries
// after forming V. The 81st entry uses U only.
#define UV MOVM.IA.W [R1,R11,R12,R14],(R0)
#define UP(x) WORD $(0xe61c1f10+(x)); WORD $(0xe61ebf11+(x))
#define UM(x) WORD $(0xe61c1f70+(x)); WORD $(0xe61ebf71+(x))
#define VP(x) WORD $(0xe611cf10+(x)); WORD $(0xe61bef11+(x)); UV
#define VM(x) WORD $(0xe611cf70+(x)); WORD $(0xe61bef71+(x)); UV

// (0,0),(1,0),(1,-1),(0,-1),(-1,-1),(-1,0),(-1,1),(0,1),(1,1).
#define FORWARD VP(2); UM(4); VM(2); UM(2); VP(4); UP(4); VP(2); UP(2)
#define REVERSE UM(2); VM(2); UM(4); VM(4); UP(2); VP(2); UP(4); VM(2)
#define GRAY \
	FORWARD; VP(6); REVERSE; UM(8); FORWARD; VM(6); REVERSE; UM(6); \
	FORWARD; VP(8); REVERSE; UP(8); FORWARD; VP(6); REVERSE; UP(6); \
	FORWARD; MOVM.IA.W [R1,R11],(R0)

// Each path starts at the first entry of physical group 1. Visit even
// groups ascending then odd groups descending. Do not reset between rows.
// R2 is the cursor for LDRD [R2,+/-offset]! throughout a pass.
#define INITIAL WORD $0xe12280d4
#define F4 WORD $0xe1a260d4
#define F5 WORD $0xe1a260d5
#define B4 WORD $0xe12260d4
#define B5 WORD $0xe12260d5
#define PLUS WORD $0xe6188f16; WORD $0xe6199f17
#define EMIT \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0)

// Full table. The two values in each pair land in different registers.
// Insert a shift or an independent sum between a load and its consumer.
#define POS45 WORD $0xe1a240d6
#define NEG45 WORD $0xe12240d6
#define POSMORE45 WORD $0xe1a240de
#define NEGMORE45 WORD $0xe12240de
#define POS67 WORD $0xe1a260de
#define NEG67 WORD $0xe12260de
#define PLUS45 WORD $0xe6188f14; WORD $0xe6199f15
#define FRONT(v) AND v<<3,R11,R6; AND v>>5,R11,R14
#define BACK(v,x,y) \
	x; AND v>>21,R11,R14; PLUS; y; PLUS45; PLUS
#define NEXT4(v,lead,x,y) \
	FRONT(v); lead; y; AND v>>13,R11,R14; PLUS45; BACK(v,x,y)
#define EIGHT MOVM.IA.W (R1),[R3,R12]

// Six groups. Three halfwords are aligned for every pass, including a
// start at byte 6 or 18. Advance the input by one full 32-byte row.
#define SIX_READ \
	MOVHU 2(R1),R3; MOVHU 4(R1),R12; MOVHU.P 32(R1),R5; \
	AND R5<<3,R11,R4; AND R5>>5,R11,R5
#define SIX_MORE \
	F5; AND R3<<3,R11,R4; PLUS; AND R3>>5,R11,R5; \
	F4; AND R12<<3,R11,R4; PLUS; F5; AND R12>>5,R11,R5; PLUS; \
	B4; PLUS; B5; PLUS

// Three groups may start at any byte. No unaligned word loads.
#define THREE_READ \
	MOVBU 1(R1),R5; MOVBU 2(R1),R12; MOVBU.P 32(R1),R4; \
	MOVW R4<<3,R4; MOVW R5<<3,R5
#define THREE_MORE F5; MOVW R12<<3,R4; PLUS; B4; PLUS
#define PARTIAL MOVM.IA.W [R8,R9],(R0); SUB.S $1,R14

TEXT ·tritWalkARM(SB),NOSPLIT,$12-24
	MOVW b+8(FP),R1
	MOVW $0,R3
stage:
	MOVW groups+20(FP),R12
	CMP $30,R3
	MOVW.EQ $2,R12
	ADD R12<<4,R1,R14
	MOVW R14,stop-4(SP)
	MOVW R3,start-8(SP)
	MOVW w+12(FP),R0
group:
	MOVM.IA.W (R1),[R2,R4,R6,R8]
	MOVW R1,nextB-12(SP)
	WORD $0xe68f3472
	WORD $0xe68f5474
	WORD $0xe68f7476
	WORD $0xe68f9478
	WORD $0xe68f2072
	WORD $0xe68f4074
	WORD $0xe68f6076
	WORD $0xe68f8078
	MOVW $0,R1
	MOVW $0,R11
	GRAY
	MOVW nextB-12(SP),R1
	MOVW stop-4(SP),R14
	CMP R14,R1
	BNE group

	MOVW dst+0(FP),R0
	MOVW a+4(FP),R1
	MOVW w+12(FP),R2
	MOVW start-8(SP),R3
	ADD R3,R1
	ADD $648,R2
	MOVW $2048,R11
	SUB $8,R11
	MOVW m+16(FP),R14
	CMP $30,R3
	BEQ tail
	MOVW groups+20(FP),R4
	CMP $32,R4
	BEQ full
	ADD R14<<3,R0
	CMP $6,R4
	BEQ six
	CMP $0,R3
	BNE threeAgain
threeFirst:
	THREE_READ
	INITIAL
	THREE_MORE
	PARTIAL
	BNE threeFirst
	B advance
threeAgain:
	THREE_READ
	MOVM.IA (R0),[R8,R9]
	B4; PLUS
	THREE_MORE
	PARTIAL
	BNE threeAgain
	B advance
six:
	CMP $0,R3
	BNE sixAgain
sixFirst:
	SIX_READ
	INITIAL
	SIX_MORE
	PARTIAL
	BNE sixFirst
	B advance
sixAgain:
	SIX_READ
	MOVM.IA (R0),[R8,R9]
	B4; PLUS
	SIX_MORE
	PARTIAL
	BNE sixAgain
advance:
	MOVW start-8(SP),R3
	MOVW groups+20(FP),R4
	ADD R4,R3
	MOVW nextB-12(SP),R1
	B stage

tail:
	ADD R14<<3,R0,R3
lastrow:
	MOVHU.P 32(R1),R12
	MOVM.IA.W (R3),[R8,R9]
	AND R12<<3,R11,R4
	AND R12>>5,R11,R5
	B4; PLUS
	F5; PLUS
	EMIT
	SUB.S $1,R14
	BNE lastrow
	RET

full:
	ADD R14<<4,R0,R14
	MOVW R14,stop-4(SP)
fullrow:
	EIGHT
	FRONT(R3)
	WORD $0xe12280d6
	POS67
	AND R3>>13,R11,R14
	BACK(R3,POSMORE45,POS67)
	NEXT4(R12,POS45,POSMORE45,POS67)
	EIGHT
	NEXT4(R3,POS45,POSMORE45,POS67)
	NEXT4(R12,POS45,POSMORE45,POS67)
	EIGHT
	NEXT4(R3,POS45,NEGMORE45,NEG67)
	NEXT4(R12,NEG45,NEGMORE45,NEG67)
	EIGHT
	NEXT4(R3,NEG45,NEGMORE45,NEG67)
	NEXT4(R12,NEG45,NEGMORE45,NEG67)
	MOVW stop-4(SP),R14
	EMIT
	CMP R14,R0
	BNE fullrow
	RET
