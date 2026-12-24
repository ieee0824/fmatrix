//go:build armprobe

// Only used by the QEMU experiment. No OS, package initialization, GC,
// goroutines or stack growth. Start in the reset state with IRQs masked.
#include "textflag.h"

TEXT ·boot(SB),NOSPLIT|NOFRAME,$0
	MOVW $0x00f00000, R13
	MOVW $0x00f80000, g
	MOVW $0x00801000, R0
	MOVW R0, 8(g)              // fixed stack guard
	MOVW $0x20201000, R1
	MOVW $0x301, R0
	MOVW R0, 48(R1)            // enable PL011 in QEMU
	BL ·run(SB)
halt:
	B halt

TEXT ·put(SB),NOSPLIT|NOFRAME,$0-4
	MOVW x+0(FP), R0
	MOVW $0x20201000, R1
	MOVW $4, R2
wait:
	MOVW 24(R1), R3
	TST $32, R3
	BNE wait
	MOVW R0, (R1)
	MOVW R0>>8, R0
	SUB.S $1, R2
	BNE wait
	RET

TEXT ·start(SB),NOSPLIT|NOFRAME,$0
	RET
TEXT ·end(SB),NOSPLIT|NOFRAME,$0
	RET

// 14 dispatched instructions. A false predicate must not load data.
// Five lines map to the same set, evicting the dirty first line. The
// final LDM reads four words in one instruction, all in the last line.
TEXT ·calibrate(SB),NOSPLIT|NOFRAME,$0
	MOVW R14, R12
	MOVW $0x0e000000, R0
	MOVW $0, R1
	MOVW $4096, R2
	BL ·start(SB)
	MOVW R1, (R0)
	MOVW (R0), R3
	CMP $0, R3
	MOVW.NE 32(R0), R3
	ADD R2, R0
	MOVW (R0), R3
	ADD R2, R0
	MOVW (R0), R3
	ADD R2, R0
	MOVW (R0), R3
	ADD R2, R0
	MOVW (R0), R3
	MOVM.IA (R0), [R3-R6]
	BL ·end(SB)
	B (R12)
