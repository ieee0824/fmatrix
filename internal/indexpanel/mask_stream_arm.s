//go:build arm.6 && armprobe && maskstreamprobe && !purego

#include "textflag.h"

// R11 gives the current starting bit within a 32-bit aligned word.
// When the field crosses the word boundary, shift in bits from the
// next word. At exact equality do not read it. This keeps the final
// row of every 32-row block within the allocated byte count.
#define ENTRY ·maskStreamRows
#define INIT MOVW $0,R11
#define ITEM(n,high) \
	MOVW (R2),R4; MOVW R4>>R11,R4; ADD $n,R11; CMP $32,R11; \
	SUB.CS $32,R11; ADD.CS $4,R2; RSB.HI $n,R11,R1; \
	MOVW.HI (R2),R12; ORR.HI R12<<R1,R4; BIC $high,R4

#include "union_rows_arm.h"
