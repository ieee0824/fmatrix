//go:build !purego

#include "textflag.h"

// a strip contains 8 packed rows, a block consumes 8 depth indices.
// R0=dst R1=left R2=right R3=strips R4=blocks R5=output stride (bytes)
// R6=right block pitch (dot) or output width (mm). R7,R8 are cursors.
#define ENTRY \
	MOVD dst+0(FP),R0; MOVD a+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD strips+24(FP),R3; MOVD blocks+32(FP),R4; MOVD step+40(FP),R5
#define ZERO4(a,b,c,d) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define START \
	MOVD R2,R7; LSR $1,R4,R8; ZERO4(V0,V1,V2,V3); ZERO4(V4,V5,V6,V7)
#define MERGE \
	VADD V4.S4,V0.S4,V0.S4; VADD V5.S4,V1.S4,V1.S4; \
	VADD V6.S4,V2.S4,V2.S4; VADD V7.S4,V3.S4,V3.S4
#define LEFT VLD1.P 64(R1),[V16.B16,V17.B16,V18.B16,V19.B16]
#define SDOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define DOT4(a,b,c,d) \
	VLD1R.P (R7)(R6),[V24.D2]; LEFT; \
	SDOT(a,16,24); SDOT(b,17,24); SDOT(c,18,24); SDOT(d,19,24)
#define DOTSTORE(a) \
	VST1.P a.S[0],(R0)(R5); VST1.P a.S[1],(R0)(R5); \
	VST1.P a.S[2],(R0)(R5); VST1.P a.S[3],(R0)(R5)

// SDOT produces two partials per row. Duplicate eight B bytes in a single
// load, keeping the same left layout as the two-row SMMLA instruction.
TEXT ·dotNative(SB), NOSPLIT, $0-56
	ENTRY
	MOVD pitch+48(FP),R6
dotrow:
	START
	TBZ $0,R4,dotpairs
	DOT4(0,1,2,3)
	CBZ R8,dotemit
dotpairs:
	DOT4(0,1,2,3)
	DOT4(4,5,6,7)
	SUBS $1,R8
	BNE dotpairs
	MERGE
dotemit:
	VADDP V1.S4,V0.S4,V16.S4
	VADDP V3.S4,V2.S4,V17.S4
	CMP $4,R5
	BNE dotscatter
	VST1.P [V16.S4,V17.S4],32(R0)
	SUBS $1,R3
	BNE dotrow
	RET
dotscatter:
	DOTSTORE(V16)
	DOTSTORE(V17)
	SUBS $1,R3
	BNE dotrow
	RET

// SMMLA produces two consecutive outputs from each of two rows. The right
// panel has an even number of columns. Odd-width stores drop one lane
// without touching the next output row or a caller-provided guard.
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define MM2(a,b,c,d) \
	FMOVQ.P 16(R7),F24; LEFT; MM(a,16,24); MM(b,17,24); MM(c,18,24); MM(d,19,24)
#define MM4 \
	VLD1.P 32(R7),[V24.B16,V25.B16]; LEFT; \
	MM(0,16,24); MM(1,16,25); MM(2,17,24); MM(3,17,25); \
	MM(4,18,24); MM(5,18,25); MM(6,19,24); MM(7,19,25)
#define MM6 \
	VLD1.P 48(R7),[V24.B16,V25.B16,V26.B16]; LEFT; \
	MM(0,16,24); MM(1,16,25); MM(2,16,26); MM(3,17,24); MM(4,17,25); MM(5,17,26); \
	MM(6,18,24); MM(7,18,25); MM(8,18,26); MM(9,19,24); MM(10,19,25); MM(11,19,26)
#define MM8 \
	VLD1.P 64(R7),[V24.B16,V25.B16,V26.B16,V27.B16]; LEFT; \
	MM(0,16,24); MM(1,16,25); MM(2,16,26); MM(3,16,27); \
	MM(4,17,24); MM(5,17,25); MM(6,17,26); MM(7,17,27); \
	MM(8,18,24); MM(9,18,25); MM(10,18,26); MM(11,18,27); \
	MM(12,19,24); MM(13,19,25); MM(14,19,26); MM(15,19,27)

#define WRITE2(a) VST1.P a.D[0],(R0)(R5); VST1.P a.D[1],(R0)(R5)
#define WRITE3(a,b) \
	VST1.P a.D[0],8(R0); VST1.P b.S[0],(R0)(R9); \
	VST1.P a.D[1],8(R0); VST1.P b.S[2],(R0)(R9)
#define ZIP4(a,b) VZIP1 b.D2,a.D2,V24.D2; VZIP2 b.D2,a.D2,V26.D2
#define WRITE4(a,b) \
	ZIP4(a,b); VST1.P [V24.S4],(R0)(R5); VST1.P [V26.S4],(R0)(R5)
#define WRITE5(a,b,c) \
	ZIP4(a,b); VST1.P [V24.S4],16(R0); VST1.P c.S[0],(R0)(R9); \
	VST1.P [V26.S4],16(R0); VST1.P c.S[2],(R0)(R9)
#define WRITE6(a,b,c) \
	ZIP4(a,b); VST1.P [V24.S4],16(R0); VST1.P c.D[0],(R0)(R9); \
	VST1.P [V26.S4],16(R0); VST1.P c.D[1],(R0)(R9)
#define WRITE7(a,b,c,d) \
	ZIP4(a,b); VST1.P [V24.S4],16(R0); VST1.P c.D[0],8(R0); VST1.P d.S[0],(R0)(R9); \
	VST1.P [V26.S4],16(R0); VST1.P c.D[1],8(R0); VST1.P d.S[2],(R0)(R9)
#define WRITE8(a,b,c,d) \
	ZIP4(a,b); VZIP1 d.D2,c.D2,V25.D2; VZIP2 d.D2,c.D2,V27.D2; \
	VST1.P [V24.S4,V25.S4],(R0)(R5); VST1.P [V26.S4,V27.S4],(R0)(R5)

TEXT ·mmNative(SB), NOSPLIT, $0-56
	ENTRY
	MOVD cols+48(FP),R6
	CMP $4,R6
	BEQ row4
	CMP $2,R6
	BEQ row2
	SUB $8,R5,R9
	CMP $3,R6
	BEQ row4
	SUB $16,R5,R9
	CMP $6,R6
	BLS row6
	SUB $24,R5,R9
	B row8

row2:
	START
	TBZ $0,R4,pairs2
	MM2(0,1,2,3)
	CBZ R8,emit2
pairs2:
	MM2(0,1,2,3)
	MM2(4,5,6,7)
	SUBS $1,R8
	BNE pairs2
	MERGE
emit2:
	WRITE2(V0)
	WRITE2(V1)
	WRITE2(V2)
	WRITE2(V3)
	SUBS $1,R3
	BNE row2
	RET

row4:
	START
	TBZ $0,R4,pairs4
	MM4
	CBZ R8,emit4
pairs4:
	MM4
	MM4
	SUBS $1,R8
	BNE pairs4
emit4:
	TBNZ $0,R6,emit3
	WRITE4(V0,V1)
	WRITE4(V2,V3)
	WRITE4(V4,V5)
	WRITE4(V6,V7)
	SUBS $1,R3
	BNE row4
	RET
emit3:
	WRITE3(V0,V1)
	WRITE3(V2,V3)
	WRITE3(V4,V5)
	WRITE3(V6,V7)
	SUBS $1,R3
	BNE row4
	RET

row6:
	START
	ZERO4(V8,V9,V10,V11)
	TBZ $0,R4,pairs6
	MM6
	CBZ R8,emit6
pairs6:
	MM6
	MM6
	SUBS $1,R8
	BNE pairs6
emit6:
	TBNZ $0,R6,emit5
	WRITE6(V0,V1,V2)
	WRITE6(V3,V4,V5)
	WRITE6(V6,V7,V8)
	WRITE6(V9,V10,V11)
	SUBS $1,R3
	BNE row6
	RET
emit5:
	WRITE5(V0,V1,V2)
	WRITE5(V3,V4,V5)
	WRITE5(V6,V7,V8)
	WRITE5(V9,V10,V11)
	SUBS $1,R3
	BNE row6
	RET

row8:
	START
	ZERO4(V8,V9,V10,V11)
	ZERO4(V12,V13,V14,V15)
	TBZ $0,R4,pairs8
	MM8
	CBZ R8,emit8
pairs8:
	MM8
	MM8
	SUBS $1,R8
	BNE pairs8
emit8:
	TBNZ $0,R6,emit7
	WRITE8(V0,V1,V2,V3)
	WRITE8(V4,V5,V6,V7)
	WRITE8(V8,V9,V10,V11)
	WRITE8(V12,V13,V14,V15)
	SUBS $1,R3
	BNE row8
	RET
emit7:
	WRITE7(V0,V1,V2,V3)
	WRITE7(V4,V5,V6,V7)
	WRITE7(V8,V9,V10,V11)
	WRITE7(V12,V13,V14,V15)
	SUBS $1,R3
	BNE row8
	RET
