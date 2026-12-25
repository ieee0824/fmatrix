// Shared by the single-segment and segmented streams in panel_arm.s.
	MOVW dst+4(FP), R0
	MOVW R0, out-4(SP)
	MOVW m+24(FP), R2
	ADD R2<<4, R0, R2
	MOVW R2, limit-8(SP)
	MOVW desc+8(FP), R1
	MOVW R1, headers-12(SP)
	MOVW items+12(FP), R1
	MOVW R1, sparse-16(SP)
	MOVW row+16(FP), R1
	MOVW R1, weights-20(SP)
	MOVW extras+20(FP), R1
	MOVW R1, counts-24(SP)
next:
	INIT
#ifdef TABLE_SEGMENTS
	// Each row restarts at the beginning of the right table.
	// R0 advances inside the dense loop, so keep the segment base.
	MOVW R0, base-28(SP)
	MOVW segments+28(FP), R2
	MOVW R2, left-32(SP)
segment:
#endif
	MOVW headers-12(SP), R1
	MOVW.P 4(R1), R2
	MOVW R1, headers-12(SP)
	CMP $0, R2
	BEQ emit
	BGT positions
	TST $0x40000000, R2
	BEQ implicit
	MOVW counts-24(SP), R1
	MOVW.P 4(R1), R2
	MOVW R1, counts-24(SP)
positions:
	MOVW sparse-16(SP), R1
#ifdef JUMP_REMAINDER
#include "entry_arm.h"
#else
#ifdef COUNTDOWN
#include "countdown_arm.h"
#else
#ifdef FRAME_ROWS
#include "frame_loop_arm.h"
#else
#ifdef OCTET8
#ifdef PREFIX8
    // R2 holds a count in octets above a count in residual records.
    SUB.S $65536,R2
    BLT suffix
prefix:
    PREFIX8
    SUB.S $65536,R2
    BGE prefix
suffix:
    ADD.S $65536,R2
    BEQ seen
#endif
    SUB.S $8, R2
    BLT check4
many8:
    OCTET8
    SUB.S $8, R2
    BGE many8
check4:
    ADD.S $4, R2
    BLT rest
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    SUB.S $4, R2
#else
	SUB.S $4, R2
	BLT rest
many:
	OFFSET4
	OFFSET4
	OFFSET4
	OFFSET4
	SUB.S $4, R2
	BGE many
#endif
rest:
	ADD.S $4, R2
	BEQ seen
one:
	OFFSET4
	SUB.S $1, R2
	BNE one
#endif
#endif
#endif
seen:
	MOVW R1, sparse-16(SP)
	MOVW headers-12(SP), R1
	MOVW -4(R1), R2
	CMP $0, R2
	BGE emit
implicit:
	// Isolate bits 16..27 before scaling. A full 4096-slot range
	// sets bit 12 in the length, which must not enter the address.
	MOVW R2<<4, R12
	MOVW R12>>20, R12
#ifdef HALF_ROWS
	ADD R12<<3, R0
#else
	ADD R12<<4, R0
#endif
	// The low half is length minus one for each nonfinal run.
	// A remainder of -1 requests
	// another run. An explicit rotate by zero selects UXTH.
	MOVHU R2@>0, R2
	MOVW weights-20(SP), R1
again:
	DENSE4
	DENSE4
	DENSE4
	DENSE4
	SUB.S $8, R2
	BGT again
	BLT more
	MOVW R1, weights-20(SP)
emit:
#ifdef TABLE_SEGMENTS
	// Keep the four accumulators live across 64 KiB boundaries.
	MOVW left-32(SP), R2
	SUB.S $1, R2
	BEQ write
	MOVW R2, left-32(SP)
	MOVW base-28(SP), R0
#ifdef HALF_ROWS
	ADD $32768, R0
#else
	ADD $65536, R0
#endif
	MOVW R0, base-28(SP)
	B segment
write:
#endif
	MOVW out-4(SP), R1
	MOVM.IA.W [R3-R6], (R1)
	MOVW R1, out-4(SP)
	MOVW limit-8(SP), R2
	CMP R2, R1
	BNE next
	RET
more:
	// R0 and R1 point just past the previous range. Skip only
	// in the right table. The left ranges are consecutive.
	MOVW counts-24(SP), R12
	MOVW.P 4(R12), R2
	MOVW R12, counts-24(SP)
#ifdef HALF_ROWS
	ADD R2>>17, R0
#else
	ADD R2>>16, R0
#endif
	MOVHU R2@>0, R2
	B again
