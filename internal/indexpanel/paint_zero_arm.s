//go:build arm.6 && armprobe && paintprobe && zerofastprobe && !purego

#include "textflag.h"

// R4 and R5 are absolute word indices. LDRD fetches lanes 0,1 in
// the first register and lanes 2,3 in the second. The two input
// words have at most 127 terms each (128*127*2 < 32768).
#define PZ_WORDS WORD $0xe18280d4; WORD $0xe18260d5
#define PZ_LOAD MOVW R4<<3,R4; MOVW R5<<3,R5; PZ_WORDS

// SADD16 R8,R8,R6 and R9,R9,R7, then SXTH and ASR for each pair.
// These instructions preserve the flags from the loop counter.
#define PZ_WRITE \
	WORD $0xe6188f16; WORD $0xe6199f17; \
	WORD $0xe6bf6078; MOVW R8->16,R7; \
	WORD $0xe6bf8079; MOVW R9->16,R9; \
	MOVM.IA.W [R6-R9],(R0)

// The packed words hold four byte selectors, or two rows each.
// A shifted AND with 0x7f8 gives the scaled dictionary byte offset.
// Keep the next two offsets independent of the current widening sum.
TEXT ·paintZero16ARM(SB),NOSPLIT,$4-16
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R2
	MOVW m+12(FP),R3
	// A []byte need not be word-aligned. Use the byte-load loop
	// for the entire stream if a multiple-register load is unsafe.
	TST $3,R1
	BNE pz16one
	SUB.S $4,R3
	BLT pz16tail
	MOVW $255,R11
	MOVW R11<<3,R11
pz16four:
	MOVM.IA.W (R1),[R12,R14]
	AND R12<<3,R11,R4
	AND R12>>5,R11,R5
	PZ_WORDS
	AND R12>>13,R11,R4
	AND R12>>21,R11,R5
	PZ_WRITE
	PZ_WORDS
	AND R14<<3,R11,R4
	AND R14>>5,R11,R5
	PZ_WRITE
	PZ_WORDS
	AND R14>>13,R11,R4
	AND R14>>21,R11,R5
	PZ_WRITE
	PZ_WORDS
	SUB.S $4,R3
	PZ_WRITE
	BGE pz16four
pz16tail:
	ADD.S $4,R3
	BEQ pz16done
pz16one:
	MOVBU 0(R1),R4
	MOVBU 1(R1),R5
	PZ_LOAD
	ADD $2,R1
	SUB.S $1,R3
	PZ_WRITE
	BNE pz16one
pz16done:
	RET

TEXT ·paintZero12ARM(SB),NOSPLIT,$4-32
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R2
	MOVW m+12(FP),R3
	MOVW left+16(FP),R12
	MOVW right+20(FP),R14

// Ordinary indices address w[i] and w[left+j]. Only a colored
// selector needs the neighbor list, so an empty lookup is safe.
// On entry i is the left discovery number, j=right+neighbor.
#define PZ_COLOR \
	MOVW degree+24(FP),R6; MOVW lookup+28(FP),R7; \
	MUL R6,R4,R8; SUB R14,R5; ADD R8,R7; ADD R5,R7; \
	ADD R12,R4; ADD R14,R4; MOVBU (R7),R5

pz12first:
	// First code: b0 and the low nibble of b1. Keep b1 for the
	// second row; an odd final row has only these two bytes.
	MOVBU 0(R1),R4
	MOVBU 1(R1),R11
	MOVW R4>>6,R5
	AND $15,R11,R6
	AND $63,R4
	ORR R6<<2,R5
	CMP R14,R5
	BHS pz12color0
	ADD R12,R5
pz12load0:
	PZ_LOAD
	SUB.S $1,R3
	PZ_WRITE
	BEQ pz12done

	// Second code: the high nibble of b1 and all of b2.
	MOVBU 2(R1),R6
	MOVW R11>>4,R4
	ORR R6<<4,R4
	MOVW R6>>2,R5
	AND $63,R4
	CMP R14,R5
	BHS pz12color1
	ADD R12,R5
pz12load1:
	PZ_LOAD
	ADD $3,R1
	SUB.S $1,R3
	PZ_WRITE
	BNE pz12first
pz12done:
	RET
pz12color0:
	PZ_COLOR
	B pz12load0
pz12color1:
	PZ_COLOR
	B pz12load1
