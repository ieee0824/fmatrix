//go:build !purego && !armprobe

#include "textflag.h"
#include "digits_arm64.h"

// For the odd modulus the upper 16 bits of each D must be dropped
// before summing. In the centered variant also remove a per-group shift.
#define SIGNED48(r,off) AND $0xffffffffffff,r,r
#define CENTER48(r,off) AND $0xffffffffffff,r,r; SUB off,r,r
#define NEGATE(bit,r) TST $(1<<bit),R8; CNEG NE,r,r
#define DIRECT(last,off) ADD last>>16,R9,R9
#define CENTERED(last,off) ADD last>>16,R9,R9; SUB off,R9,R9
// End-around carry. The final sum is away from both endpoints.
#define ENDAROUND ADD R9->48,R9,R9; SUB R17,R9,R9; OUTPUT48

#define SCAN28X3(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,8,R2,R9); \
	GET48(9,8,R4,R10); \
	GET48(18,9,R5,R11); \
	load(R9,R19); \
	NEGATE(8,R9); \
	load(R10,R20); \
	NEGATE(17,R10); \
	ADD R10,R9,R9; \
	finish(R11,R21); \
	ENDAROUND

#define SCAN28X4(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,6,R2,R9); \
	GET48(7,6,R4,R10); \
	GET48(14,6,R5,R11); \
	GET48(21,6,R6,R12); \
	load(R9,R19); \
	NEGATE(6,R9); \
	load(R10,R20); \
	NEGATE(13,R10); \
	load(R11,R21); \
	NEGATE(20,R11); \
	ADD R10,R9,R9; \
	ADD R11,R9,R9; \
	finish(R12,R22); \
	ENDAROUND

#define SCAN28X5(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,4,R2,R9); \
	GET48(5,4,R4,R10); \
	GET48(10,5,R5,R11); \
	GET48(16,5,R6,R12); \
	GET48(22,5,R7,R13); \
	load(R9,R19); \
	NEGATE(4,R9); \
	load(R10,R20); \
	NEGATE(9,R10); \
	load(R11,R21); \
	NEGATE(15,R11); \
	load(R12,R22); \
	NEGATE(21,R12); \
	ADD R10,R9,R9; \
	ADD R12,R11,R11; \
	ADD R11,R9,R9; \
	finish(R13,R23); \
	ENDAROUND

#define SCAN32X3(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,9,R2,R9); \
	GET48(10,10,R4,R10); \
	GET48(21,10,R5,R11); \
	load(R9,R19); \
	NEGATE(9,R9); \
	load(R10,R20); \
	NEGATE(20,R10); \
	ADD R10,R9,R9; \
	finish(R11,R21); \
	ENDAROUND

#define SCAN32X4(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,7,R2,R9); \
	GET48(8,7,R4,R10); \
	GET48(16,7,R5,R11); \
	GET48(24,7,R6,R12); \
	load(R9,R19); \
	NEGATE(7,R9); \
	load(R10,R20); \
	NEGATE(15,R10); \
	load(R11,R21); \
	NEGATE(23,R11); \
	ADD R10,R9,R9; \
	ADD R11,R9,R9; \
	finish(R12,R22); \
	ENDAROUND

#define SCAN32X5(load,finish) \
	MOVWU.P 4(R1),R8; \
	GET48(0,5,R2,R9); \
	GET48(6,5,R4,R10); \
	GET48(12,5,R5,R11); \
	GET48(18,6,R6,R12); \
	GET48(25,6,R7,R13); \
	load(R9,R19); \
	NEGATE(5,R9); \
	load(R10,R20); \
	NEGATE(11,R10); \
	load(R11,R21); \
	NEGATE(17,R11); \
	load(R12,R22); \
	NEGATE(24,R12); \
	ADD R10,R9,R9; \
	ADD R12,R11,R11; \
	ADD R11,R9,R9; \
	finish(R13,R23); \
	ENDAROUND

TEXT ·wrapRows(SB),NOSPLIT,$0-56
	MOVD dst+0(FP),R0
	MOVD masks+8(FP),R1
	MOVD table+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD id+32(FP),R14
	MOVD adjust+40(FP),R15
	MOVD delta+48(FP),R17
	MOVD $0x800800800800,R16
	CMP $6,R14
	BLT selectWrap
	LDP (R15),(R19,R20)
	LDP 16(R15),(R21,R22)
	MOVD 32(R15),R23
selectWrap:
	CMP $0,R14
	BEQ wrap28x3
	CMP $1,R14
	BEQ wrap28x4
	CMP $2,R14
	BEQ wrap28x5
	CMP $3,R14
	BEQ wrap32x3
	CMP $4,R14
	BEQ wrap32x4
	CMP $5,R14
	BEQ wrap32x5
	CMP $6,R14
	BEQ center28x3
	CMP $7,R14
	BEQ center28x4
	CMP $8,R14
	BEQ center28x5
	CMP $9,R14
	BEQ center32x3
	CMP $10,R14
	BEQ center32x4
	B center32x5

wrap28x3:
	ADD $1536,R2,R4
	ADD $3070,R2,R5
wrap28x3row:
	SCAN28X3(SIGNED48,DIRECT)
	BNE wrap28x3row
	RET

center28x3:
	ADD $1536,R2,R4
	ADD $3070,R2,R5
center28x3row:
	SCAN28X3(CENTER48,CENTERED)
	BNE center28x3row
	RET

wrap28x4:
	ADD $384,R2,R4
	ADD $768,R2,R5
	ADD $1150,R2,R6
wrap28x4row:
	SCAN28X4(SIGNED48,DIRECT)
	BNE wrap28x4row
	RET

center28x4:
	ADD $384,R2,R4
	ADD $768,R2,R5
	ADD $1150,R2,R6
center28x4row:
	SCAN28X4(CENTER48,CENTERED)
	BNE center28x4row
	RET

wrap28x5:
	ADD $96,R2,R4
	ADD $192,R2,R5
	ADD $384,R2,R6
	ADD $574,R2,R7
wrap28x5row:
	SCAN28X5(SIGNED48,DIRECT)
	BNE wrap28x5row
	RET

center28x5:
	ADD $96,R2,R4
	ADD $192,R2,R5
	ADD $384,R2,R6
	ADD $574,R2,R7
center28x5row:
	SCAN28X5(CENTER48,CENTERED)
	BNE center28x5row
	RET

wrap32x3:
	ADD $3072,R2,R4
	ADD $9214,R2,R5
wrap32x3row:
	SCAN32X3(SIGNED48,DIRECT)
	BNE wrap32x3row
	RET

center32x3:
	ADD $3072,R2,R4
	ADD $9214,R2,R5
center32x3row:
	SCAN32X3(CENTER48,CENTERED)
	BNE center32x3row
	RET

wrap32x4:
	ADD $768,R2,R4
	ADD $1536,R2,R5
	ADD $2302,R2,R6
wrap32x4row:
	SCAN32X4(SIGNED48,DIRECT)
	BNE wrap32x4row
	RET

center32x4:
	ADD $768,R2,R4
	ADD $1536,R2,R5
	ADD $2302,R2,R6
center32x4row:
	SCAN32X4(CENTER48,CENTERED)
	BNE center32x4row
	RET

wrap32x5:
	ADD $192,R2,R4
	ADD $384,R2,R5
	ADD $576,R2,R6
	ADD $958,R2,R7
wrap32x5row:
	SCAN32X5(SIGNED48,DIRECT)
	BNE wrap32x5row
	RET

center32x5:
	ADD $192,R2,R4
	ADD $384,R2,R5
	ADD $576,R2,R6
	ADD $958,R2,R7
center32x5row:
	SCAN32X5(CENTER48,CENTERED)
	BNE center32x5row
	RET
