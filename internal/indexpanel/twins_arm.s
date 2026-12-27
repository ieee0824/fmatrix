//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"
#include "pitch_scan.h"

// Produce every mask in numerical order. A stage reads exactly its
// previous prefix and appends the same prefix plus one right row.
TEXT ·twinAllARM(SB),NOSPLIT,$4-16
	MOVW w+0(FP),R0
	MOVW b+4(FP),R1
	MOVW width+8(FP),R2
	MOVW ng+12(FP),R3
tgroup:
	MOVW R0,R4
	MOVW $0,R8
	MOVW $0,R9
	MOVM.IA.W [R8,R9],(R0)
	MOVW $1,R11
	MOVW R2,R14
tstage:
	MOVW.P 4(R1),R5
	SHELFHALF
	MOVW R11,R6
	MOVW R4,R12
tfill:
	MOVM.IA.W (R12),[R8,R9]
	WORD $0xe6188f15
	WORD $0xe6199f17
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R6
	BNE tfill
	MOVW R11<<1,R11
	SUB.S $1,R14
	BNE tstage
	SUB.S $1,R3
	BNE tgroup
	RET

// Two 4-bit tables per original group. LDRD's base and register
// offset are 8-byte aligned; the dictionary keys need no alignment.
#define TLO \
	MOVBU.P 1(R1),R11; AND $15,R11,R5; MOVW R5<<3,R5
#define THI \
	AND $240,R11,R5; MOVW R5>>1,R5; ADD $128,R5
#define TPLUS \
	WORD $0xe6188f16; WORD $0xe6199f17
#define TSINGLE \
	TLO; WORD $0xe18280d5; THI; WORD $0xe18260d5; TPLUS

TEXT ·twinJoinARM(SB),NOSPLIT,$0-20
	MOVW dst+0(FP),R0
	MOVW masks+4(FP),R1
	MOVW tmp+8(FP),R2
	MOVW n+12(FP),R3
	MOVW size+16(FP),R4
	CMP $2,R4
	BEQ tstartpair
tsingle:
	TSINGLE
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R3
	BNE tsingle
	RET
tstartpair:
	ADD $256,R2,R4
tpair:
	TSINGLE
	TLO
	WORD $0xe18460d5
	TPLUS
	THI
	WORD $0xe18460d5
	TPLUS
	MOVM.IA.W [R8,R9],(R0)
	SUB.S $1,R3
	BNE tpair
	RET

// Select a fixed unroll once per product. The 8- and 16-table cases
// use the original kernels unchanged. No data-dependent inner branches.
#define TBEGIN \
	MOVW R12,R2; MOVW $0,R8; MOVW $0,R9; PITCH_FOUR; PITCH_FOUR
#define TEND(loop) \
	WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; \
	MOVW R9->16,R9; MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14; BNE loop; RET

TEXT ·twinScanARM(SB),NOSPLIT,$4-24
	MOVW dst+0(FP),R0
	MOVW rows+4(FP),R1
	MOVW w+8(FP),R12
	MOVW m+12(FP),R14
	MOVW pitchB+16(FP),R3
	MOVW ng+20(FP),R4
	CMP $9,R4
	BEQ tnine
	CMP $10,R4
	BEQ tten
	CMP $11,R4
	BEQ televen
	CMP $12,R4
	BEQ ttwelve
	CMP $13,R4
	BEQ tthirteen
	CMP $14,R4
	BEQ tfourteen
tfifteen:
	TBEGIN
	PITCH_FOUR
	PITCH_BYTE
	PITCH_BYTE
	PITCH_BYTE
	TEND(tfifteen)
tfourteen:
	TBEGIN
	PITCH_FOUR
	PITCH_BYTE
	PITCH_BYTE
	TEND(tfourteen)
tthirteen:
	TBEGIN
	PITCH_FOUR
	PITCH_BYTE
	TEND(tthirteen)
ttwelve:
	TBEGIN
	PITCH_FOUR
	TEND(ttwelve)
televen:
	TBEGIN
	PITCH_BYTE
	PITCH_BYTE
	PITCH_BYTE
	TEND(televen)
tten:
	TBEGIN
	PITCH_BYTE
	PITCH_BYTE
	TEND(tten)
tnine:
	TBEGIN
	PITCH_BYTE
	TEND(tnine)
