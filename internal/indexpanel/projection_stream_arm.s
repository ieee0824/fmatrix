//go:build arm.6 && armprobe && quickprobe && !purego

#include "textflag.h"

// Low R11 bits of R12 are the unread suffix (packed at the low end).
// If fewer than q bits remain, append one word exactly once. No
// unaligned access, terminal lookahead, or temporary array of masks.
// The final field masks off any bits belonging to the next record.
#define TAKE(q) \
	MOVW R12,R4; CMP $q,R11; MOVW.CC (R2),R12; ADD.CC $4,R2; \
	ORR.CC R12<<R11,R4; RSB.CC $q,R11,R5; MOVW.CC R12>>R5,R12; \
	MOVW.CS R12>>q,R12; ADD.CC $32,R11; SUB $q,R11
#define SLICE(start,end) \
	MOVW R4<<(32-end),R5; MOVW R5>>(32-end+start),R5
#define FIRST(q,w) \
	TAKE(q); SLICE(0,w); MOVW R5<<3,R5; WORD $0xe18380d5
#define MORE(start,end,base) \
	SLICE(start,end); ADD $base,R5; MOVW R5<<3,R5; WORD $0xe18360d5; \
	WORD $0xe6188f16; WORD $0xe6199f17
#define FINISH \
	WORD $0xe6bf4078; MOVW R8->16,R5; WORD $0xe6bf6079; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0); SUB.S $1,R14

TEXT ·projectionStream(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW src+4(FP),R2
	MOVW table+8(FP),R3
	MOVW count+12(FP),R14
	MOVW id+16(FP),R4
	MOVW $0,R11
	MOVW $0,R12
	CMP $0,R4
	BEQ stream24x3
	CMP $1,R4
	BEQ stream25x3
	CMP $2,R4
	BEQ stream26x3
	CMP $3,R4
	BEQ stream27x3
	CMP $4,R4
	BEQ stream28x3
	CMP $5,R4
	BEQ stream29x3
	CMP $6,R4
	BEQ stream30x3
	CMP $7,R4
	BEQ stream31x3
	CMP $8,R4
	BEQ stream24x4
	CMP $9,R4
	BEQ stream25x4
	CMP $10,R4
	BEQ stream26x4
	CMP $11,R4
	BEQ stream27x4
	CMP $12,R4
	BEQ stream28x4
	CMP $13,R4
	BEQ stream29x4
	CMP $14,R4
	BEQ stream30x4
	CMP $15,R4
	BEQ stream31x4
	UNDEF
stream24x3:
	FIRST(24,8)
	MORE(8,16,256)
	MORE(16,24,512)
	FINISH
	BNE stream24x3
	RET
stream25x3:
	FIRST(25,8)
	MORE(8,16,256)
	MORE(16,25,512)
	FINISH
	BNE stream25x3
	RET
stream26x3:
	FIRST(26,8)
	MORE(8,17,256)
	MORE(17,26,768)
	FINISH
	BNE stream26x3
	RET
stream27x3:
	FIRST(27,9)
	MORE(9,18,512)
	MORE(18,27,1024)
	FINISH
	BNE stream27x3
	RET
stream28x3:
	FIRST(28,9)
	MORE(9,18,512)
	MORE(18,28,1024)
	FINISH
	BNE stream28x3
	RET
stream29x3:
	FIRST(29,9)
	MORE(9,19,512)
	MORE(19,29,1536)
	FINISH
	BNE stream29x3
	RET
stream30x3:
	FIRST(30,10)
	MORE(10,20,1024)
	MORE(20,30,2048)
	FINISH
	BNE stream30x3
	RET
stream31x3:
	FIRST(31,10)
	MORE(10,20,1024)
	MORE(20,31,2048)
	FINISH
	BNE stream31x3
	RET
stream24x4:
	FIRST(24,6)
	MORE(6,12,64)
	MORE(12,18,128)
	MORE(18,24,192)
	FINISH
	BNE stream24x4
	RET
stream25x4:
	FIRST(25,6)
	MORE(6,12,64)
	MORE(12,18,128)
	MORE(18,25,192)
	FINISH
	BNE stream25x4
	RET
stream26x4:
	FIRST(26,6)
	MORE(6,12,64)
	MORE(12,19,128)
	MORE(19,26,256)
	FINISH
	BNE stream26x4
	RET
stream27x4:
	FIRST(27,6)
	MORE(6,13,64)
	MORE(13,20,192)
	MORE(20,27,320)
	FINISH
	BNE stream27x4
	RET
stream28x4:
	FIRST(28,7)
	MORE(7,14,128)
	MORE(14,21,256)
	MORE(21,28,384)
	FINISH
	BNE stream28x4
	RET
stream29x4:
	FIRST(29,7)
	MORE(7,14,128)
	MORE(14,21,256)
	MORE(21,29,384)
	FINISH
	BNE stream29x4
	RET
stream30x4:
	FIRST(30,7)
	MORE(7,14,128)
	MORE(14,22,256)
	MORE(22,30,512)
	FINISH
	BNE stream30x4
	RET
stream31x4:
	FIRST(31,7)
	MORE(7,15,128)
	MORE(15,23,384)
	MORE(23,31,640)
	FINISH
	BNE stream31x4
	RET
