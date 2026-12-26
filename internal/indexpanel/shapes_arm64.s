//go:build !armprobe && !purego

#include "textflag.h"

// The eight masks all include offset zero. In each half of the
// widened sum one vector or one lane suffices. Mask 7 uses one
// two-register store. No output byte is unused or written twice.
#define ADDR \
	MOVHU.P 2(R2),R8; AND $255,R8,R9; LSR $8,R8; \
	ADD R9<<2,R1,R3; ADD R8<<2,R1,R4
#define LOWER WORD $0x0e240008
#define BOTH \
	ADDR; VLD1 (R3),[V0.B16]; VLD1 (R4),[V4.B16]; \
	LOWER; WORD $0x4e240009
#define LOW1 FMOVD.P F8,8(R0)
#define LOW2 VST1.P [V8.H8],16(R0)
#define HIGH2 FMOVD.P F9,8(R0)
#define HIGH3 VST1.P V9.D[1],8(R0)
#define HIGH23 VST1.P [V9.H8],16(R0)
#define SHAPE0 ADDR; FMOVS (R3),F0; FMOVS (R4),F4; LOWER; LOW1
#define SHAPE1 ADDR; FMOVD (R3),F0; FMOVD (R4),F4; LOWER; LOW2
#define SHAPE2 BOTH; LOW1; HIGH2
#define SHAPE3 BOTH; LOW2; HIGH2
#define SHAPE4 BOTH; LOW1; HIGH3
#define SHAPE5 BOTH; LOW2; HIGH3
#define SHAPE6 BOTH; LOW1; HIGH23
#define SHAPE7 BOTH; VST1.P [V8.H8,V9.H8],32(R0)
#define BUCKET(body,loop,next) \
	MOVHU.P 2(R6),R5; CBZ R5,next; TBZ $0,R5,loop; \
	body; SUBS $1,R5; BEQ next; \
loop: body; body; SUBS $2,R5; BNE loop

TEXT ·shapeFill(SB),NOSPLIT,$0-41
	MOVD out+0(FP),R0
	MOVD ext+8(FP),R1
	MOVD starts+16(FP),R2
	MOVD counts+24(FP),R6
	MOVD regions+32(FP),R7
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
	SUBS $1,R7
	BNE region
	MOVBU last+40(FP),R7
	CBZ R7,done
	ADD $228,R1,R2
	MOVD $16,R6
even:
	VLD2.P 32(R1),[V0.S4,V1.S4]
	VLD2.P 32(R2),[V4.S4,V5.S4]
	WORD $0x0e200082
	WORD $0x4e200083
	VST1.P [V2.H8,V3.H8],32(R0)
	SUBS $1,R6
	BNE even
done:
	RET
