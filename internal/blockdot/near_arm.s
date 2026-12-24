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
#ifdef FM_SHORT_TAIL
#include "tail_arm.h"
part7:
	PAIR4
part6:
	PAIR($0xe790e825,$0xe6855415,$0xe68f5075,$0xe7033e15)
part5:
	PAIR($0xe790e826,$0xe6866416,$0xe68f6076,$0xe7033e16)
part4:
	PAIR($0xe790e827,$0xe6877417,$0xe68f7077,$0xe7033e17)
part3:
	PAIR($0xe790e828,$0xe6888418,$0xe68f8078,$0xe7033e18)
part2:
	PAIR($0xe790e829,$0xe6899419,$0xe68f9079,$0xe7033e19)
part1:
	PAIR($0xe790e82b,$0xe68bb41b,$0xe68fb07b,$0xe7033e1b)
#else
one:
	MOVW.P 4(R1), R4
	PAIR4
	SUB.S $1, R2
	BNE one
#endif
done:
	MOVW R3, ret+12(FP)
	RET


// Aligned preparation. Compare positions measured backwards from
// the end. Pending = 0xffffffff means there is no available partner.
// The segment length is at most 16384, so unsigned subtraction from
// that sentinel can never give an allowed distance.
#define COUNTBYTE(mask,pos,next) \
	TST mask, R5; \
	BEQ next; \
	SUB pos, R1, R6; \
	SUB R6, R3, R7; \
	CMP R2, R7; \
	ADD.HI $1, R4; \
	MOVW.HI R6, R3; \
	MOVW.LS $-1, R3

TEXT ·countClose(SB),NOSPLIT|NOFRAME,$0-16
	MOVW src+0(FP), R0
	MOVW n+4(FP), R1
	MOVW radius+8(FP), R2
	MOVW $-1, R3
	MOVW $0, R4
countword:
	MOVW.P 4(R0), R5
	CMP $0, R5
	BEQ countnext
	COUNTBYTE($0xff,$0,lane1)
lane1:
	COUNTBYTE($0xff00,$1,lane2)
lane2:
	COUNTBYTE($0xff0000,$2,lane3)
lane3:
	COUNTBYTE($0xff000000,$3,countnext)
countnext:
	SUB.S $4, R1
	BNE countword
	MOVW R4, ret+12(FP)
	RET

// A new record starts as a singleton. Its second weight and the
// displacement of the selected right-vector plane are added only
// on a hit. Use ADD because a plane need not have a power-of-two size.
#define CLOSE(pos,hit,next) \
	AND.S $255, R5, R9; \
	BEQ next; \
	SUB pos, R1, R6; \
	SUB R6, R3, R7; \
	CMP R2, R7; \
	BLS hit; \
	SUB R6, R4, R11; \
	ORR R11<<18, R9; \
	MOVW.P R9, 4(R8); \
	MOVW R6, R3; \
	B next
#define MATCH \
	SUB $1, R7; \
	MUL R4, R7, R11; \
	MOVW -4(R8), R12; \
	ADD R11<<18, R12; \
	ORR R9<<8, R12; \
	MOVW R12, -4(R8); \
	MOVW $-1, R3

TEXT ·emitClose(SB),NOSPLIT|NOFRAME,$0-20
	MOVW src+4(FP), R0
	MOVW n+8(FP), R1
	MOVW radius+12(FP), R2
	MOVW $-1, R3
	MOVW R1, R4
	MOVW dst+0(FP), R8
sendword:
	MOVW.P 4(R0), R5
	CMP $0, R5
	BEQ sendnext
	CLOSE($0,hit0,send1)
hit0:
	MATCH
send1:
	MOVW R5>>8, R5
	CLOSE($1,hit1,send2)
hit1:
	MATCH
send2:
	MOVW R5>>8, R5
	CLOSE($2,hit2,send3)
hit2:
	MATCH
send3:
	MOVW R5>>8, R5
	CLOSE($3,hit3,sendnext)
hit3:
	MATCH
sendnext:
	SUB.S $4, R1
	BNE sendword
	MOVW dst+0(FP), R0
	SUB R0, R8
	MOVW R8>>2, R8
	MOVW R8, ret+16(FP)
	RET
