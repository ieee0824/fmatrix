//go:build armprobe && !columns

#include "textflag.h"

TEXT ·pause(SB),NOSPLIT|NOFRAME,$0
	RET
TEXT ·resume(SB),NOSPLIT|NOFRAME,$0
	RET

// Two reads of a single line around five conflicting, dirty stores.
// The stores occur on the guest but must not enter the counters or
// evict the original line from the simulated data cache.
TEXT ·calibrateExclusion(SB),NOSPLIT|NOFRAME,$0
	MOVW R14,R12
	MOVW $0x0e000000,R0
	MOVW $0x23b4,R1
	MOVW $4096,R3
	BL ·start(SB)
	MOVW (R0),R2
	BL ·pause(SB)
	MOVW R0,R4
	ADD R3,R4
	MOVW R1,(R4)
	ADD R3,R4
	MOVW R1,(R4)
	ADD R3,R4
	MOVW R1,(R4)
	ADD R3,R4
	MOVW R1,(R4)
	ADD R3,R4
	MOVW R1,(R4)
	BL ·resume(SB)
	MOVW (R0),R2
	BL ·end(SB)
	MOVW R12,R14
	RET
