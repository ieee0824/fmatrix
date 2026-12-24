//go:build armprobe && !columns

#include "textflag.h"

// The BEQ is taken on 6,4,2. The BNE is taken on 6,5,4,3,2.
// The two load streams miss twice in the arena and once in work.
TEXT ·calibrateBranches(SB),NOSPLIT|NOFRAME,$0
	MOVW R14, R12
	MOVW $6, R0
	MOVW $0x02000000, R1
	MOVW $0x0e000000, R2
	BL ·start(SB)
branchloop:
	MOVW (R1), R4
	MOVW 32(R1), R4
	TST $1, R0
	BEQ skip
	MOVW (R2), R4
skip:
	SUB.S $1, R0
	BNE branchloop
	BL ·end(SB)
	B (R12)
