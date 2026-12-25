//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// The same segment reader and four lane SMLADs as panel_arm.s.
// A group of fewer than eight slots always uses ordinary words.
#define INIT \
	MOVW b+0(FP), R0; \
	MOVW $0, R3; \
	MOVW $0, R4; \
	MOVW $0, R5; \
	MOVW $0, R6
#define WEIGHT4 \
	WORD $0xe68ee41e; \
	WORD $0xe68fe07e
#define ACC4 \
	WORD $0xe703371e; \
	WORD $0xe704481e; \
	WORD $0xe705591e; \
	WORD $0xe7066b1e
#define OFFSET4 \
	MOVW.P 4(R1), R14; \
	ADD R14>>16, R0, R12; \
	MOVM.IA (R12), [R7-R9,R11]; \
	WEIGHT4; \
	ACC4
#define DENSE4 \
	MOVW.P 4(R1), R12; \
	WORD $0xe68fe07c; \
	MOVM.IA.W (R0), [R7-R9,R11]; \
	ACC4; \
	WORD $0xe68fe47c; \
	MOVM.IA.W (R0), [R7-R9,R11]; \
	ACC4
#define TABLE_SEGMENTS

#define OCTET8 \
    OFFSET4; OFFSET4; OFFSET4; OFFSET4; \
    OFFSET4; OFFSET4; OFFSET4; OFFSET4
TEXT ·octetWords4(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef OCTET8

// R12 is the address of four pairs from the signed right table.
// Read each signed-byte pair together. The block is word-aligned.
#define APPLY(off) \
    MOVM.IA (R12), [R7-R9,R11]; \
    MOVHU off(R1),R14; \
    WEIGHT4; \
    ACC4
#define HALFWORD(off) \
    MOVHU off(R1),R12; \
    ADD R12<<4,R0,R12
#define OCTET8 \
    HALFWORD(16); APPLY(0); HALFWORD(18); APPLY(2); \
    HALFWORD(20); APPLY(4); HALFWORD(22); APPLY(6); \
    HALFWORD(24); APPLY(8); HALFWORD(26); APPLY(10); \
    HALFWORD(28); APPLY(12); HALFWORD(30); APPLY(14); \
    ADD $32,R1
TEXT ·octetIndex16(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef OCTET8

// Shift counts are selected at assembly time. Each access is naturally
// aligned, including the two fields split across words (2 and 5).
#define LOW(off) \
    MOVHU off(R1),R12; BIC $0xf000,R12; ADD R12<<4,R0,R12
#define HIGH(off) \
    MOVHU off(R1),R12; BIC $15,R12; ADD R12,R0,R12
#define OCTET8 \
    LOW(16); APPLY(0); \
    MOVW 16(R1),R12; MOVW R12<<8,R12; MOVW R12>>20,R12; ADD R12<<4,R0,R12; APPLY(2); \
    MOVBU 19(R1),R12; MOVBU 20(R1),R14; AND $15,R14; ORR R14<<8,R12; ADD R12<<4,R0,R12; APPLY(4); \
    HIGH(20); APPLY(6); LOW(22); APPLY(8); \
    MOVHU 22(R1),R12; MOVBU 24(R1),R14; MOVW R12>>12,R12; ORR R14<<4,R12; ADD R12<<4,R0,R12; APPLY(10); \
    MOVW 24(R1),R12; MOVW R12<<12,R12; MOVW R12>>20,R12; ADD R12<<4,R0,R12; APPLY(12); \
    HIGH(26); APPLY(14); \
    ADD $28,R1
TEXT ·octetIndex12(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"

#define PREFIX8 OCTET8
TEXT ·octetSplit12(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef PREFIX8

// A common row address in R0. All absolute and relative fields stay
// in their own word; the two interior seven-bit masks are ARM immediates.
// Read only naturally aligned bytes, halfwords and words.
#define RELBYTE(off) \
    MOVBU off(R1),R12; ADD R12<<4,R0,R12
#define PREFIX8 \
    LOW(16); MOVW R12,R0; APPLY(0); \
    MOVBU 19(R1),R12; BIC $3,R12; ADD R12<<2,R0,R12; APPLY(2); \
    MOVW 16(R1),R12; AND $0x03f80000,R12; ADD R12>>15,R0,R12; APPLY(4); \
    MOVW 16(R1),R12; AND $0x0007f000,R12; ADD R12>>8,R0,R12; APPLY(6); \
    RELBYTE(20); APPLY(8); RELBYTE(21); APPLY(10); \
    RELBYTE(22); APPLY(12); RELBYTE(23); APPLY(14); \
    ADD $24,R1; MOVW base-28(SP),R0
TEXT ·octetBase8(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef PREFIX8

#include "paired_ops_arm.h"

// Paired8 uses the same absolute suffix as Base8. Word 0 contains
// u0:12, d1:6, d3:7, d2:7 from the most significant end.
// Supply weights for slots 1 and 0 in the LDM that reads word 0.
// Do slots 7..4 next, then 3 and 2, so that the final byte load
// advances the stream. Restore the segment's base after each octet.
#define PAIRED8 \
    MOVM.IA (R1),[R7,R14]; \
    MOVW R7>>20,R12; ADD R12<<4,R0; \
    AND $0xfc000,R7,R12; ADD R12>>10,R0,R12; \
    MOVM.IA (R12),[R7-R9,R11]; ODD_HELD; \
    MOVM.IA (R0),[R7-R9,R11]; EVEN_PAIR; \
    AT_BYTE(23); ODD_PAIR(16); AT_BYTE(22); EVEN_PAIR; \
    AT_BYTE(21); ODD_PAIR(12); AT_BYTE(20); EVEN_PAIR; \
    MOVHU (R1),R12; AND $0x3f80,R12; ADD R12>>3,R0,R12; \
    MOVM.IA (R12),[R7-R9,R11]; ODD_PAIR(8); \
    MOVBU.P 24(R1),R12; AND $127,R12; ADD R12<<4,R0,R12; \
    MOVM.IA (R12),[R7-R9,R11]; EVEN_PAIR
#define PREFIX8 PAIRED8; MOVW base-28(SP),R0
TEXT ·octetPaired8(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef PREFIX8
#undef OCTET8

#define COUNTDOWN
TEXT ·octetRaw8(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"

#define WALK_ANCHORS
TEXT ·octetWalk8(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef WALK_ANCHORS
#undef COUNTDOWN

#define JUMP_REMAINDER
#define DIRECT_WORDS
TEXT ·octetJumpWords(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef DIRECT_WORDS

TEXT ·octetJumpWalk(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"

#define DIRECT_CHOICE
TEXT ·octetDirectChoice(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
#undef DIRECT_CHOICE
#undef JUMP_REMAINDER

#include "frame_groups_arm.h"
