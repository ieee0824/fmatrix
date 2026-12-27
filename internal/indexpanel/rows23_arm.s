//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && !purego

#include "textflag.h"
#include "pick_scan.h"

#define INITIAL \
	MOVW dst+0(FP),R0; MOVW b+4(FP),R1; \
	MOVW code+8(FP),R2; MOVW groups+12(FP),R3
#define TWO_LO(src) \
	AND $127,src,R5; AND $0xff00,src,R6; \
	WORD $0xe7915105; WORD $0xe7916326
#define TWO_HI(src) \
	AND $0x7f0000,src,R5; MOVW src>>24,R6; \
	WORD $0xe7915725; WORD $0xe7916106
#define FOUR_PAIRS \
	TWO_LO(R4); PICK_SUM2; PICK_STORE; \
	TWO_HI(R4); PICK_SUM2; PICK_STORE; \
	TWO_LO(R11); PICK_SUM2; PICK_STORE; \
	TWO_HI(R11); PICK_SUM2; PICK_STORE

// Unrolled fixed row width. Mixed-degree ELL reads a zero quartet
// at b[128] in the caller's prepared workspace, even on two-term rows.
TEXT ·ellTwoARM(SB),NOSPLIT,$0-16
	INITIAL
two:
	MOVM.IA.W (R2),[R4,R11]
	FOUR_PAIRS
	SUB.S $1,R3
	BNE two
	RET

#define SUM_ALL PICK_SUM2; WORD $0xe6888077; WORD $0xe6899477; PICK_STORE
TEXT ·ellThreeARM(SB),NOSPLIT,$0-16
	INITIAL
three:
	MOVM.IA.W (R2),[R4,R11,R12]
	PICK24_A
	AND $0xff0000,R4,R7
	WORD $0xe7917727
	SUM_ALL
	PICK24_B
	AND $0xff00,R11,R7
	WORD $0xe7917327
	SUM_ALL
	PICK24_C
	AND $255,R12,R7
	WORD $0xe7917107
	SUM_ALL
	PICK24_D
	MOVW R12>>24,R7
	WORD $0xe7917107
	SUM_ALL
	SUB.S $1,R3
	BNE three
	RET

// Same records and inner arithmetic as pickZero24ARM's mixed block.
// Remove the group test and the short path.
TEXT ·pred24ARM(SB),NOSPLIT,$0-16
	INITIAL
pred:
	MOVM.IA.W (R2),[R4,R11,R12]
	PICK24_A
	AND.S $0xff0000,R4,R7
	WORD $0x17917727
	PICK_SUM3
	PICK_STORE
	PICK24_B
	AND.S $0xff00,R11,R7
	WORD $0x17917327
	PICK_SUM3
	PICK_STORE
	PICK24_C
	AND.S $255,R12,R7
	WORD $0x17917107
	PICK_SUM3
	PICK_STORE
	PICK24_D
	MOVW.S R12>>24,R7
	WORD $0x17917107
	PICK_SUM3
	PICK_STORE
	SUB.S $1,R3
	BNE pred
	RET

TEXT ·block23ARM(SB),NOSPLIT,$0-16
	INITIAL
block:
	MOVM.IA.W (R2),[R4,R11]
	TST $128,R4
	BNE extra
	FOUR_PAIRS
	SUB.S $1,R3
	BNE block
	RET
extra:
	MOVW.P 4(R2),R12
	TWO_LO(R4)
	AND.S $255,R12,R7
	WORD $0x17917107
	PICK_SUM3
	PICK_STORE
	TWO_HI(R4)
	AND.S $0xff00,R12,R7
	WORD $0x17917327
	PICK_SUM3
	PICK_STORE
	TWO_LO(R11)
	AND.S $0xff0000,R12,R7
	WORD $0x17917727
	PICK_SUM3
	PICK_STORE
	TWO_HI(R11)
	MOVW.S R12>>24,R7
	WORD $0x17917107
	PICK_SUM3
	PICK_STORE
	SUB.S $1,R3
	BNE block
	RET

// Only LDRBNE advances the cursor into the stream of extra indices.
#define SPLIT_TERM(mask,src) \
	TST $mask,src; MOVBU.NE.P 1(R12),R7; WORD $0x17917107; \
	PICK_SUM3; PICK_STORE

TEXT ·split23ARM(SB),NOSPLIT,$0-16
	INITIAL
	ADD R3<<3,R2,R12
split:
	MOVM.IA.W (R2),[R4,R11]
	TWO_LO(R4)
	SPLIT_TERM(128,R4)
	TWO_HI(R4)
	SPLIT_TERM(0x800000,R4)
	TWO_LO(R11)
	SPLIT_TERM(128,R11)
	TWO_HI(R11)
	SPLIT_TERM(0x800000,R11)
	SUB.S $1,R3
	BNE split
	RET

// A real third index can be zero. Test the distance before adding
// the middle index, and keep the flags through both modulo reductions.
#define ORBIT_ADD \
	ADD R5,R6; ADD $1,R6; AND $127,R6; \
	AND.S $63,R7; ADD R6,R7; AND $127,R7; \
	WORD $0xe7915105; WORD $0xe7916106; WORD $0x17917107; \
	PICK_SUM3; PICK_STORE
#define ORBIT_LO(src) \
	AND $127,src,R5; MOVW src>>7,R6; AND $63,R6; \
	MOVW src>>13,R7; ORBIT_ADD
#define ORBIT_HI(src,shift) \
	MOVW src>>19,R5; AND $127,R5; MOVW src>>26,R6; \
	MOVW R12>>shift,R7; ORBIT_ADD

TEXT ·orbit19ARM(SB),NOSPLIT,$0-16
	INITIAL
orbit:
	MOVM.IA.W (R2),[R4,R11,R12]
	ORBIT_LO(R4)
	ORBIT_LO(R11)
	ORBIT_LO(R12)
	ORBIT_HI(R4,19)
	ORBIT_HI(R11,25)
	SUB.S $1,R3
	BNE orbit
	RET
