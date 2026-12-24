//go:build arm.6 && !purego

#include "textflag.h"

// Signed halfwords for x[j] and x[j+d]. PKHBT keeps the lower
// halfword of the first and the shifted lower halfword of the second.
#define FORM \
	MOVB.P 1(R0), R4; \
	MOVB.P 1(R1), R5; \
	WORD $0xe6844815; \
	MOVW.P R4, 4(R2)

TEXT ·formPairs(SB),NOSPLIT|NOFRAME,$0-16
	MOVW x+0(FP), R0
	MOVW y+4(FP), R1
	MOVW dst+8(FP), R2
	MOVW n+12(FP), R3
form:
	FORM
	FORM
	FORM
	FORM
	FORM
	FORM
	FORM
	FORM
	SUB.S $1, R3
	BNE form
	RET

// The high 16 bits encode an aligned byte address. A shifted-register
// load uses it before the same word is unpacked into two signed halves:
// LDR lr,[r0,v,lsr #16]; PKHBT v,v,v,lsl #8; SXTB16 v,v;
// SMLAD r3,v,lr,r3. Only R0 and R1 contain pointers.
#define PAIR(a,b,c,d) WORD a; WORD b; WORD c; WORD d
#define PAIR4 PAIR($0xe790e824,$0xe6844414,$0xe68f4074,$0xe7033e14)

TEXT ·dotNear(SB),NOSPLIT,$4-16
	MOVW buf+0(FP), R0
	MOVW items+4(FP), R1
	MOVW n+8(FP), R2
	MOVW $0, R3
	SUB.S $8, R2
	BLT leftover
pairs:
	MOVM.IA.W (R1), [R4-R9,R11,R12]
	PAIR4
	PAIR($0xe790e825,$0xe6855415,$0xe68f5075,$0xe7033e15)
	PAIR($0xe790e826,$0xe6866416,$0xe68f6076,$0xe7033e16)
	PAIR($0xe790e827,$0xe6877417,$0xe68f7077,$0xe7033e17)
	PAIR($0xe790e828,$0xe6888418,$0xe68f8078,$0xe7033e18)
	PAIR($0xe790e829,$0xe6899419,$0xe68f9079,$0xe7033e19)
	PAIR($0xe790e82b,$0xe68bb41b,$0xe68fb07b,$0xe7033e1b)
	PAIR($0xe790e82c,$0xe68cc41c,$0xe68fc07c,$0xe7033e1c)
	SUB.S $8, R2
	BGE pairs
leftover:
	ADD.S $8, R2
	BEQ done
one:
	MOVW.P 4(R1), R4
	PAIR4
	SUB.S $1, R2
	BNE one
done:
	MOVW R3, ret+12(FP)
	RET
