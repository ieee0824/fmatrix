//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe && !purego

#include "textflag.h"

TEXT ·basesAddARM(SB),NOSPLIT,$0-12
	MOVW tmp+0(FP),R0
	MOVW a+4(FP),R1
	MOVW b+8(FP),R2
	MOVW $16,R3
biasloop:
	MOVM.IA (R0),[R6,R7]
	WORD $0xe6166f11 // SADD16 R6,R6,R1
	WORD $0xe6177f12 // SADD16 R7,R7,R2
	MOVM.IA.W [R6,R7],(R0)
	SUB.S $1,R3
	BNE biasloop
	RET

// Like twinJoinARM's two-byte path. STRD with post-index R12
// supports 8-byte contiguous and 16-byte alternating entries.
#define NLO MOVBU.P 1(R1),R11; AND $15,R11,R5; MOVW R5<<3,R5
#define NHI AND $240,R11,R5; MOVW R5>>1,R5; ADD $128,R5
#define SUM4 WORD $0xe6188f16; WORD $0xe6199f17
TEXT ·basesBuildARM(SB),NOSPLIT,$0-20
	MOVW dst+0(FP),R0
	MOVW keys+4(FP),R1
	MOVW tmp+8(FP),R2
	MOVW n+12(FP),R3
	MOVW stride+16(FP),R12
	ADD $256,R2,R4
buildpair:
	NLO
	WORD $0xe18280d5
	NHI
	WORD $0xe18260d5
	SUM4
	NLO
	WORD $0xe18460d5
	SUM4
	NHI
	WORD $0xe18460d5
	SUM4
	WORD $0xe08080fc // STRD R8,R9,[R0],R12
	SUB.S $1,R3
	BNE buildpair
	RET

#define NEG WORD $0xe10360d5; SUM4
#define POS WORD $0xe18360d5; SUM4
#define FINISH(label) \
	WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
	MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14; BNE label; RET
#define NEXT ADD R12,R3
#define PRE AND R4<<3,R11,R5
#define NEW MOVW.P 4(R1),R4; PRE
#define P1 AND R4>>5,R11,R5; POS
#define P2 AND R4>>13,R11,R5; NEG
#define P3 AND R4>>21,R11,R5; POS
#define START ADD $8,R2,R3; NEW; WORD $0xe10280d5; P1

TEXT ·basesSignedARM(SB),NOSPLIT,$4-24
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW start+8(FP),R2
	MOVW m+12(FP),R14
	MOVW pitch+16(FP),R12
	MOVW offset+20(FP),R4
	MOVW $2040,R11
	CMP $0,R4
	BEQ apart
offsetloop:
	START
	NEXT; P2; P3
	NEXT; NEW; NEG; P1
	NEXT; P2; P3
	FINISH(offsetloop)
apart:
	START
	NEXT; P2; ADD $8,R3; P3
	NEXT; NEW; NEG; ADD $8,R3; P1
	NEXT; P2; ADD $8,R3; P3
	FINISH(apart)

// W in {1,2,4,...,256}. R11 = (2W-1)*8, R2 = (2W-2)*8,
// R12 = (W-1)*8. BIC exploits zeros supplied by the word edges.
// Offset pairs in units of 8 bytes:
//   2W-1-2*byte0, 2*byte1, then byte2, 2W-1-byte3.
#define LOW MOVW.P 4(R1),R4; BIC R4<<4,R11,R5
#define NEXT3(step) \
	AND R4>>4,R2,R5; POS; ADD $step,R3; \
	AND R4>>13,R12,R5; POS; BIC R4>>21,R11,R5; POS
#define READLOOP(label,step,back) \
	LOW; WORD $0xe18380d5; NEXT3(step); ADD $step,R3; \
	LOW; POS; NEXT3(step); SUB $back,R3; FINISH(label)
TEXT ·basesLanesARM(SB),NOSPLIT,$4-20
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW start+8(FP),R3
	MOVW m+12(FP),R14
	MOVW width+16(FP),R4
	SUB $1,R4,R12
	MOVW R12<<3,R12
	MOVW R12<<1,R2
	ADD $8,R2,R11
	CMP $256,R4
	BEQ lane256
	CMP $128,R4
	BEQ lane128
	CMP $64,R4
	BEQ lane64
	CMP $32,R4
	BEQ lane32
	CMP $16,R4
	BEQ lane16
	CMP $8,R4
	BEQ lane8
	CMP $4,R4
	BEQ lane4
	CMP $2,R4
	BEQ lane2
lane1:
	READLOOP(lane1,16,48)
lane2:
	READLOOP(lane2,32,96)
lane4:
	READLOOP(lane4,64,192)
lane8:
	READLOOP(lane8,128,384)
lane16:
	READLOOP(lane16,256,768)
lane32:
	READLOOP(lane32,512,1536)
lane64:
	READLOOP(lane64,1024,3072)
lane128:
	READLOOP(lane128,2048,6144)
lane256:
	READLOOP(lane256,4096,12288)
