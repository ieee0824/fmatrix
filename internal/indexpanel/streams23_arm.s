//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && streams23probe && !purego

#include "textflag.h"
#include "pick_scan.h"

#define INITIAL \
	MOVW dst+0(FP),R0; MOVW b+4(FP),R1; \
	MOVW code+8(FP),R2; MOVW groups+12(FP),R3
#define MARKED_PAIR \
	MOVBU.P 1(R2),R4; MOVBU.P 1(R2),R6; AND $127,R4,R5; \
	WORD $0xe7915105; WORD $0xe7916106; TST $128,R4
#define THIRD(ptr) \
	MOVBU.NE.P 1(ptr),R7; WORD $0x17917107; PICK_SUM3; PICK_STORE
#define ROW_FLAG MARKED_PAIR; THIRD(R2)

TEXT ·rowFlagARM(SB),NOSPLIT,$0-16
	INITIAL
flag:
	ROW_FLAG
	ROW_FLAG
	ROW_FLAG
	ROW_FLAG
	SUB.S $1,R3
	BNE flag
	RET

// The same marked bytes and base loads. Skip all four optional
// instructions with a taken branch if the third index is absent.
#define ROW_BRANCH(done) \
	MARKED_PAIR; PICK_SUM2; BEQ done; \
	MOVBU.P 1(R2),R7; WORD $0xe7917107; \
	WORD $0xe6888077; WORD $0xe6899477

TEXT ·rowBranchARM(SB),NOSPLIT,$0-16
	INITIAL
branch:
	ROW_BRANCH(end0)
end0:
	PICK_STORE
	ROW_BRANCH(end1)
end1:
	PICK_STORE
	ROW_BRANCH(end2)
end2:
	PICK_STORE
	ROW_BRANCH(end3)
end3:
	PICK_STORE
	SUB.S $1,R3
	BNE branch
	RET

// CMP R5,R6 in architectural order. A reversed pair is a triple.
// All four conditional instructions use HI; the loaded bytes are unsigned.
#define ROW_SWAP \
	MOVBU.P 1(R2),R5; MOVBU.P 1(R2),R6; CMP R6,R5; \
	WORD $0xe7915105; WORD $0xe7916106; \
	MOVBU.HI.P 1(R2),R7; WORD $0x87917107; PICK_SUM2; \
	WORD $0x86888077; WORD $0x86899477; PICK_STORE

TEXT ·rowSwapARM(SB),NOSPLIT,$0-16
	INITIAL
swap:
	ROW_SWAP
	ROW_SWAP
	ROW_SWAP
	ROW_SWAP
	SUB.S $1,R3
	BNE swap
	RET

// In both loops R2 reads four pairs with identical byte loads and R12
// consumes the optional thirds. Inline places the next group after those
// thirds. The separate stream advances R2 by a fixed eight bytes.
#define BYTE_PAIR(x,y) \
	MOVBU x(R2),R4; MOVBU y(R2),R6; AND $127,R4,R5; \
	WORD $0xe7915105; WORD $0xe7916106; TST $128,R4; THIRD(R12)
#define BYTE_GROUP \
	BYTE_PAIR(0,1); BYTE_PAIR(2,3); BYTE_PAIR(4,5); BYTE_PAIR(6,7)

TEXT ·inlineFourARM(SB),NOSPLIT,$0-16
	INITIAL
inline:
	ADD $8,R2,R12
	BYTE_GROUP
	MOVW R12,R2
	SUB.S $1,R3
	BNE inline
	RET

TEXT ·byteFourARM(SB),NOSPLIT,$0-16
	INITIAL
	ADD R3<<3,R2,R12
separate:
	BYTE_GROUP
	ADD $8,R2
	SUB.S $1,R3
	BNE separate
	RET
