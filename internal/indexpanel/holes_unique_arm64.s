//go:build !armprobe && !purego

#include "textflag.h"

#define LOAD24 \
	MOVHU.P 2(R2),R8; MOVBU.P 1(R2),R12; ORR R12<<16,R8,R8
#define STORE_AVG \
	FMOVD (R1)(R9<<3),F0; FMOVD (R5)(R10<<3),F1; \
	VSHADD V1.H4,V0.H4,V0.H4; FMOVD.P F0,8(R0); SUBS $1,R3

TEXT ·compactResults(SB),NOSPLIT,$0-48
	MOVD out+0(FP),R0
	MOVD table+8(FP),R1
	MOVD data+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD stride+32(FP),R4
	MOVD second+40(FP),R5
	ADD R5<<3,R1,R5
	CMP $2,R4
	BNE wide
narrow:
	MOVHU.P 2(R2),R8
	UBFX $0,R8,$8,R9
	UBFX $8,R8,$8,R10
	STORE_AVG
	BNE narrow
	RET
wide:
	LOAD24
	UBFX $0,R8,$12,R9
	UBFX $12,R8,$12,R10
	STORE_AVG
	BNE wide
	RET

#define EMIT \
	FMOVD (R1)(R8<<3),F0; VSXTL V0.H4,V0.S4; VST1.P [V0.S4],16(R0); SUBS $1,R3

TEXT ·indexedResults(SB),NOSPLIT,$0-40
	MOVD dst+0(FP),R0
	MOVD products+8(FP),R1
	MOVD codes+16(FP),R2
	MOVD rows+24(FP),R3
	MOVD width+32(FP),R4
	CMP $2,R4
	BNE wide
narrow:
	MOVHU.P 2(R2),R8
	EMIT
	BNE narrow
	RET
wide:
	LOAD24
	EMIT
	BNE wide
	RET
