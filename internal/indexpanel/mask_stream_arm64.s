//go:build !armprobe && !purego

#include "textflag.h"

// Four loads cover [0,27) with no guard space. Row starts relative
// to the load base are 0,27 | 6,33 | 4,31 | 10,37. With 31-bit
// words the middle four fields require four overlapping loads.
#define BITS27(op) \
	MOVD (R1),R14; MOVD 6(R1),R15; \
	op(R14,0); op(R14,27); op(R15,6); op(R15,33); \
	MOVD 13(R1),R14; MOVD 19(R1),R15; \
	op(R14,4); op(R14,31); op(R15,10); op(R15,37); ADD $27,R1
#define BITS31(op) \
	MOVD (R1),R14; MOVD 7(R1),R15; \
	op(R14,0); op(R14,31); op(R15,6); \
	MOVD 11(R1),R14; MOVD 15(R1),R15; \
	op(R14,5); op(R15,4); \
	MOVD 19(R1),R14; MOVD 23(R1),R15; \
	op(R14,3); op(R15,2); op(R15,33); ADD $31,R1
#define WORDS(op) \
	MOVD (R1),R14; MOVD 8(R1),R15; \
	op(R14,0); op(R14,32); op(R15,0); op(R15,32); \
	MOVD 16(R1),R14; MOVD 24(R1),R15; \
	op(R14,0); op(R14,32); op(R15,0); op(R15,32); ADD $32,R1

// Extract each table index directly from the load, including fields
// crossing a byte boundary. The final SADDL widens the four sums.
#define PICK(word,off,start,width,base,idx,v) \
	UBFX $(off+start),word,$width,idx; FMOVD (base)(idx<<3),v
#define FINISH \
	WORD $0x0e620000; VST1.P [V0.S4],16(R0)
#define SUM3 \
	VADD V1.H4,V0.H4,V0.H4; FINISH
#define SUM4 \
	VADD V3.H4,V2.H4,V2.H4; SUM3
#define SUM5 \
	VADD V1.H4,V0.H4,V0.H4; VADD V3.H4,V2.H4,V2.H4; \
	VADD V4.H4,V0.H4,V0.H4; FINISH
#define W28G3(x,o) \
	PICK(x,o,0,9,R2,R9,F0); \
	PICK(x,o,9,9,R4,R10,F1); \
	PICK(x,o,18,9,R5,R11,F2); \
	SUM3
#define W28G4(x,o) \
	PICK(x,o,0,7,R2,R9,F0); \
	PICK(x,o,7,7,R4,R10,F1); \
	PICK(x,o,14,7,R5,R11,F2); \
	PICK(x,o,21,6,R6,R12,F3); \
	SUM4
#define W28G5(x,o) \
	PICK(x,o,0,5,R2,R9,F0); \
	PICK(x,o,5,5,R4,R10,F1); \
	PICK(x,o,10,6,R5,R11,F2); \
	PICK(x,o,16,6,R6,R12,F3); \
	PICK(x,o,22,5,R7,R13,F4); \
	SUM5
#define W32G3(x,o) \
	PICK(x,o,0,10,R2,R9,F0); \
	PICK(x,o,10,11,R4,R10,F1); \
	PICK(x,o,21,10,R5,R11,F2); \
	SUM3
#define W32G4(x,o) \
	PICK(x,o,0,8,R2,R9,F0); \
	PICK(x,o,8,8,R4,R10,F1); \
	PICK(x,o,16,8,R5,R11,F2); \
	PICK(x,o,24,7,R6,R12,F3); \
	SUM4
#define W32G5(x,o) \
	PICK(x,o,0,6,R2,R9,F0); \
	PICK(x,o,6,6,R4,R10,F1); \
	PICK(x,o,12,6,R5,R11,F2); \
	PICK(x,o,18,7,R6,R12,F3); \
	PICK(x,o,25,6,R7,R13,F4); \
	SUM5

TEXT ·maskStreamRows(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD masks+8(FP),R1
	MOVD table+16(FP),R2
	MOVD count+24(FP),R3
	MOVD id+32(FP),R13
	AND $7,R13,R12
	CMP $0,R12
	BEQ g28x3
	CMP $1,R12
	BEQ g28x4
	CMP $2,R12
	BEQ g28x5
	CMP $3,R12
	BEQ g32x3
	CMP $4,R12
	BEQ g32x4
	B g32x5

g28x3:
	ADD $4096,R2,R4
	ADD $8192,R2,R5
	TBNZ $3,R13,g28x3raw
g28x3bits:
	BITS27(W28G3)
	SUBS $1,R3
	BNE g28x3bits
	RET
g28x3raw:
	WORDS(W28G3)
	SUBS $1,R3
	BNE g28x3raw
	RET

g28x4:
	ADD $1024,R2,R4
	ADD $2048,R2,R5
	ADD $3072,R2,R6
	TBNZ $3,R13,g28x4raw
g28x4bits:
	BITS27(W28G4)
	SUBS $1,R3
	BNE g28x4bits
	RET
g28x4raw:
	WORDS(W28G4)
	SUBS $1,R3
	BNE g28x4raw
	RET

g28x5:
	ADD $256,R2,R4
	ADD $512,R2,R5
	ADD $1024,R2,R6
	ADD $1536,R2,R7
	TBNZ $3,R13,g28x5raw
g28x5bits:
	BITS27(W28G5)
	SUBS $1,R3
	BNE g28x5bits
	RET
g28x5raw:
	WORDS(W28G5)
	SUBS $1,R3
	BNE g28x5raw
	RET

g32x3:
	ADD $8192,R2,R4
	ADD $24576,R2,R5
	TBNZ $3,R13,g32x3raw
g32x3bits:
	BITS31(W32G3)
	SUBS $1,R3
	BNE g32x3bits
	RET
g32x3raw:
	WORDS(W32G3)
	SUBS $1,R3
	BNE g32x3raw
	RET

g32x4:
	ADD $2048,R2,R4
	ADD $4096,R2,R5
	ADD $6144,R2,R6
	TBNZ $3,R13,g32x4raw
g32x4bits:
	BITS31(W32G4)
	SUBS $1,R3
	BNE g32x4bits
	RET
g32x4raw:
	WORDS(W32G4)
	SUBS $1,R3
	BNE g32x4raw
	RET

g32x5:
	ADD $512,R2,R4
	ADD $1024,R2,R5
	ADD $1536,R2,R6
	ADD $2560,R2,R7
	TBNZ $3,R13,g32x5raw
g32x5bits:
	BITS31(W32G5)
	SUBS $1,R3
	BNE g32x5bits
	RET
g32x5raw:
	WORDS(W32G5)
	SUBS $1,R3
	BNE g32x5raw
	RET
