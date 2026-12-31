//go:build arm && armprobe

#include "textflag.h"

// Enable CP10/11 as in tools/armcheck/start.S. Use nearest rounding.
TEXT ·vfp(SB),NOSPLIT|NOFRAME,$0
	MRC 15, 0, R0, C1, C0, 2
	ORR $0x00f00000, R0
	MCR 15, 0, R0, C1, C0, 2
	MOVW $0, R0
	MCR 15, 0, R0, C7, C5, 4
	MOVW $0x40000000, R0
	WORD $0xeee80a10  // VMSR FPEXC, R0
	MOVW $0, R0
	WORD $0xeee10a10  // VMSR FPSCR, R0
	RET
