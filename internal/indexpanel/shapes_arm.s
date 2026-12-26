//go:build arm.6 && armprobe && shapeprobe && !purego

#include "textflag.h"

// Step is the distance to the next live start in bytes.
// Each EMIT reads two int8x4 rows and writes one int16x4 sum.
#define EMIT(step) \
	MOVW.P step(R4), R5; MOVW.P step(R3), R6; \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476; \
	MOVM.IA.W [R8,R9], (R0)
#define SHAPE0 EMIT(4)
#define SHAPE1 EMIT(4); EMIT(4)
#define SHAPE2 EMIT(8); EMIT(4)
#define SHAPE3 EMIT(4); EMIT(4); EMIT(4)
#define SHAPE4 EMIT(12); EMIT(4)
#define SHAPE5 EMIT(4); EMIT(8); EMIT(4)
#define SHAPE6 EMIT(8); EMIT(4); EMIT(4)
#define SHAPE7 EMIT(4); EMIT(4); EMIT(4); EMIT(4)
#define BUCKET(body,loop,next) \
	MOVHU.P 2(R11),R12; CMP $0,R12; BEQ next; \
loop: MOVHU.P 2(R2), R5; AND $255,R5,R6; ADD R6<<2,R1,R4; \
	MOVW R5>>8,R6; ADD R6<<2,R1,R3; \
	body; SUB.S $1,R12; BNE loop

TEXT ·shapeFill(SB),NOSPLIT,$0-21
	MOVW out+0(FP),R0
	MOVW ext+4(FP),R1
	MOVW starts+8(FP),R2
	MOVW counts+12(FP),R11
	MOVW regions+16(FP),R7
region:
	BUCKET(SHAPE0,l0,b1)
b1:
	BUCKET(SHAPE1,l1,b2)
b2:
	BUCKET(SHAPE2,l2,b3)
b3:
	BUCKET(SHAPE3,l3,b4)
b4:
	BUCKET(SHAPE4,l4,b5)
b5:
	BUCKET(SHAPE5,l5,b6)
b6:
	BUCKET(SHAPE6,l6,b7)
b7:
	BUCKET(SHAPE7,l7,nextRegion)
nextRegion:
	SUB.S $1,R7
	BNE region
	MOVBU last+20(FP),R5
	CMP $0,R5
	BEQ done
	ADD $228,R1,R3
	MOVW R1,R4
	MOVW $16,R7
even:
	EMIT(8)
	EMIT(8)
	EMIT(8)
	EMIT(8)
	SUB.S $1,R7
	BNE even
done:
	RET
