//go:build !armprobe && !purego

#include "textflag.h"

// Exactly one recipe per slot. No read past the end of either table.
#define LOAD(i,a,b) MOVBU (2*i)(R3),a; MOVBU (2*i+1)(R3),b
#define VALUE(a,b,x,y,u,v) FMOVD (R1)(a<<3),x; FMOVD (R2)(b<<3),y; VADD v.H4,u.H4,u.H4

TEXT ·subsetFill(SB),NOSPLIT,$0-40
	MOVD out+0(FP),R0
	MOVD low+8(FP),R1
	MOVD high+16(FP),R2
	MOVD codes+24(FP),R3
	MOVD count+32(FP),R4
	CMP $4,R4
	BLT tail
block:
	LOAD(0,R5,R6)
	LOAD(1,R7,R8)
	LOAD(2,R9,R10)
	LOAD(3,R11,R12)
	ADD $8,R3
	VALUE(R5,R6,F0,F1,V0,V1)
	VALUE(R7,R8,F2,F3,V2,V3)
	VALUE(R9,R10,F4,F5,V4,V5)
	VALUE(R11,R12,F6,F7,V6,V7)
	FSTPD.P (F0,F2),16(R0)
	FSTPD.P (F4,F6),16(R0)
	SUB $4,R4
	CMP $4,R4
	BGE block
tail:
	CBZ R4,done
one:
	LOAD(0,R5,R6)
	VALUE(R5,R6,F0,F1,V0,V1)
	ADD $2,R3
	FMOVD.P F0,8(R0)
	SUBS $1,R4
	BNE one
done:
	RET
