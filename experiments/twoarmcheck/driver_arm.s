//go:build armprobe && arm.6

#include "textflag.h"

// One invocation per matrix. boot_arm.s supplies the UART and markers.
TEXT ·run(SB),NOSPLIT,$36-0
	MOVW $0x31504d46, R0
	MOVW R0, 4(R13)
	BL ·put(SB)
	BL ·start(SB)
	BL ·end(SB)
	BL ·calibrate(SB)

	// Put the one 4,096-slot table in the plugin's work region.
	MOVW $0x06000000, R0
	MOVW $0x0e000000, R1
	MOVW $16384, R2
copytable:
	MOVW.P 4(R0), R3
	MOVW.P R3, 4(R1)
	SUB.S $1, R2
	BNE copytable
	MOVW.P 4(R0), R1
	MOVW R1, left-4(SP)
matrix:
	// desc, items, dense, extras, row count
	MOVM.IA.W (R0), [R1-R5]
	ADD $12, R13, R6
	MOVM.IA [R1-R5], (R6)
	MOVW R0, job-8(SP)
	MOVW $0x0e000000, R0
	MOVW R0, 4(R13)
	MOVW $0x0c000000, R0
	MOVW R0, 8(R13)
	BL ·start(SB)
	BL ·streamRows4(SB)
	BL ·end(SB)

	// put uses only R0-R3. Verify all four lanes in Python.
	MOVW 8(R13), R4
	MOVW 28(R13), R5
	ADD R5<<4, R4, R5
send:
	MOVW.P 4(R4), R0
	MOVW R0, 4(R13)
	BL ·put(SB)
	CMP R5, R4
	BNE send
	MOVW job-8(SP), R0
	MOVW left-4(SP), R1
	SUB.S $1, R1
	MOVW R1, left-4(SP)
	BNE matrix
	MOVW $0x314b4f51, R0
	MOVW R0, 4(R13)
	BL ·put(SB)
	RET
