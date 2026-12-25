//go:build chainbench && !purego

#include "textflag.h"

DATA ·bagOrder4<>+0(SB)/8, $0x3121110130201000
DATA ·bagOrder4<>+8(SB)/8, $0x3323130332221202
GLOBL ·bagOrder4<>(SB), RODATA|NOPTR, $16

#define BAG_BEGIN \
	MOVD b+0(FP), R0; MOVD dst+8(FP), R1; \
	MOVD positions+16(FP), R2; MOVD header+32(FP), R4; \
	MOVD rows+40(FP), R5; MOVD groups+48(FP), R6; \
	MOVD blank+56(FP), R7; \
	CBZ R7, nonzero; \
	VEOR V0.B16, V0.B16, V0.B16; \
empty: \
	MOVHU.P 2(R5), R11; ADD R11<<4, R1, R11; \
	VST1 [V0.S4], (R11); SUBS $1, R7; BNE empty; \
nonzero: \
	CBZ R6, done

// Every group reuses its last 1..4 signed coefficients in V17.
// Weights for the preceding quartets are in V16. Only the last
// quartet can be incomplete. Load its exact width even at a guard page.
#define BAG4 \
	MOVHU 2(R2), R13; MOVHU 4(R2), R14; MOVHU 6(R2), R15; MOVHU.P 8(R2), R12; \
	FMOVS (R0)(R12<<2), F24; FMOVS (R0)(R13<<2), F25; \
	FMOVS (R0)(R14<<2), F26; FMOVS (R0)(R15<<2), F27; \
	VTBL V31.B16, [V24.B16,V25.B16,V26.B16,V27.B16], V20.B16

#define BAG3 \
	MOVHU 2(R2), R13; MOVHU 4(R2), R14; MOVHU.P 6(R2), R12; \
	FMOVS (R0)(R12<<2), F24; FMOVS (R0)(R13<<2), F25; FMOVS (R0)(R14<<2), F26; \
	VTBL V31.B16, [V24.B16,V25.B16,V26.B16], V20.B16
#define BAG2 \
	MOVHU 2(R2), R13; MOVHU.P 4(R2), R12; \
	FMOVS (R0)(R12<<2), F24; FMOVS (R0)(R13<<2), F25; \
	VTBL V31.B16, [V24.B16,V25.B16], V20.B16
#define BAG1 \
	MOVHU.P 2(R2), R12; FMOVS (R0)(R12<<2), F24; \
	VTBL V31.B16, [V24.B16], V20.B16

// SDOT V0.4S, V20.16B, V16.4B[0] then the final V17.4B[0].
#define BAG_STREAM(ROW,LOOP,LAST,LOAD) \
ROW: \
	MOVHU.P 2(R5), R11; ADD R11<<4, R1, R11; \
	VEOR V0.B16, V0.B16, V0.B16; \
	CBZ R8, LAST; \
	MOVD R3, R16; MOVD R8, R17; \
LOOP: \
	FMOVS.P 4(R16), F16; BAG4; \
	WORD $0x4f90e280; SUBS $4, R17; BNE LOOP; \
LAST: \
	LOAD; WORD $0x4f91e280; \
	VST1 [V0.S4], (R11); SUBS $1, R9; BNE ROW; B advance

TEXT ·bagWords4(SB),NOSPLIT,$0-64
	BAG_BEGIN
	MOVD values+24(FP), R3
	MOVD $·bagOrder4<>(SB), R11
	VLD1 (R11), [V31.B16]
group:
	MOVWU.P 4(R4), R9
	AND $3, R9, R10
	AND $65532, R9, R8
	LSR $16, R9
	ADD $1, R9
	ADD R8, R3, R19
	CBZ R10, one
	CMP $1, R10
	BEQ two
	CMP $2, R10
	BEQ three
	FMOVS.P 4(R19), F17
	BAG_STREAM(row4,loop4,last4,BAG4)
three:
	MOVBU 2(R19), R12
	MOVHU.P 3(R19), R13
	ORR R12<<16, R13, R13
	FMOVD R13, F17
	BAG_STREAM(row3,loop3,last3,BAG3)
two:
	MOVHU.P 2(R19), R13
	FMOVD R13, F17
	BAG_STREAM(row2,loop2,last2,BAG2)
one:
	MOVBU.P 1(R19), R13
	FMOVD R13, F17
	BAG_STREAM(row1,loop1,last1,BAG1)
advance:
	MOVD R19, R3
	SUBS $1, R6
	BNE group
done:
	RET

#define BAG_RUN_BODY(RUN,FOUR,REST,LAST,SCALE) \
RUN: \
	MOVHU.P 2(R16), R10; \
	MOVB R10, R12; \
	VDUP R12, V5.H8; \
	LSR $8, R10; \
	VEOR V2.B16, V2.B16, V2.B16; \
	VEOR V3.B16, V3.B16, V3.B16; \
	SUBS $3, R10; \
	BLT REST; \
FOUR: \
	MOVHU 2(R2), R13; \
	MOVHU 4(R2), R14; \
	MOVHU 6(R2), R15; \
	MOVHU.P 8(R2), R12; \
	FMOVS (R0)(R12<<2), F24; \
	FMOVS (R0)(R13<<2), F25; \
	FMOVS (R0)(R14<<2), F26; \
	FMOVS (R0)(R15<<2), F27; \
	WORD $0x0e381042; \
	WORD $0x0e391063; \
	WORD $0x0e3a1042; \
	WORD $0x0e3b1063; \
	SUBS $4, R10; \
	BGE FOUR; \
REST: \
	VADD V3.H8, V2.H8, V2.H8; \
	ADDS $4, R10; \
	BEQ SCALE; \
LAST: \
	MOVHU.P 2(R2), R12; \
	FMOVS (R0)(R12<<2), F24; \
	WORD $0x0e381042; \
	SUBS $1, R10; \
	BNE LAST; \
SCALE: \
	WORD $0x0e658040; \
	SUBS $1, R17; \
	BNE RUN

// A run has at most 256 terms. SADDW accumulates signed bytes
// in halfword pairs. SMLAL then scales and widens to four words.
TEXT ·bagRuns4(SB),NOSPLIT,$0-64
	BAG_BEGIN
	MOVD runs+24(FP), R3
group:
	MOVWU.P 4(R4), R9
	MOVHU R9, R8
	ADD $1, R8
	LSR $16, R9
	ADD $1, R9
row:
	MOVHU.P 2(R5), R11
	ADD R11<<4, R1, R11
	VEOR V0.B16, V0.B16, V0.B16
	MOVD R8, R17
	MOVD R3, R16
	BAG_RUN_BODY(run,four,rest,last,scale)
	VST1 [V0.S4], (R11)
	SUBS $1, R9
	BNE row
	MOVD R16, R3
	SUBS $1, R6
	BNE group
done:
	RET

// All four coefficients are copies in an inline class. A single
// broadcast survives both the row loop and every complete quartet.
#define MIX_UNIFORM(ROW,LOOP,TAIL,LOAD) \
ROW: \
	MOVHU.P 2(R5), R11; ADD R11<<4, R1, R11; \
	VEOR V0.B16, V0.B16, V0.B16; CBZ R8, TAIL; MOVD R8, R17; \
LOOP: \
	BAG4; WORD $0x4f91e280; SUBS $4, R17; BNE LOOP; \
TAIL: \
	LOAD; WORD $0x4f91e280; VST1 [V0.S4], (R11); \
	SUBS $1, R9; BNE ROW; B nextclass

TEXT ·mixBag4(SB),NOSPLIT,$0-72
	BAG_BEGIN
	MOVD values+24(FP), R3
	MOVD runs+64(FP), R20
	MOVD $·bagOrder4<>(SB), R11
	VLD1 (R11), [V31.B16]
group:
	MOVWU.P 4(R4), R9
	MOVHU R9, R8
	LSR $16, R9
	ADD $1, R9
	CMP $0xf700, R8
	BLO uniform
	CMP $0xfc00, R8
	BLO literal
	CMP $0xfe00, R8
	BLO split
	SUB $0xfe00, R8
	ADD $1, R8
rowrun:
	MOVHU.P 2(R5), R11
	ADD R11<<4, R1, R11
	VEOR V0.B16, V0.B16, V0.B16
	MOVD R8, R17
	MOVD R20, R16
	BAG_RUN_BODY(run,four,rest,last,scale)
	VST1 [V0.S4], (R11)
	SUBS $1, R9
	BNE rowrun
	MOVD R16, R20
	B nextclass
uniform:
	VDUP R8, V17.B16
	LSR $8, R8
	AND $3, R8, R10
	AND $252, R8
	CBZ R10, inline1
	CMP $1, R10
	BEQ inline2
	CMP $2, R10
	BEQ inline3
	MIX_UNIFORM(c4,l4,t4,BAG4)
inline3:
	MIX_UNIFORM(c3,l3,t3,BAG3)
inline2:
	MIX_UNIFORM(c2,l2,t2,BAG2)
inline1:
	MIX_UNIFORM(c1,l1,t1,BAG1)
split:
	SUB $0xfc00, R8
	ADD $1, R8
	MOVHU.P 2(R20), R21
rowsplit:
	MOVHU.P 2(R5), R11
	ADD R11<<4, R1, R11
	VEOR V0.B16, V0.B16, V0.B16
	MOVD R8, R17
	MOVD R20, R16
	BAG_RUN_BODY(runx,fourx,restx,lastx,scalex)
	// Continue in the same four accumulators with the literal suffix.
	MOVD R3, R23
	SUBS $4, R21, R22
	BLT remain
quartets:
	FMOVS.P 4(R23), F16
	BAG4
	WORD $0x4f90e280
	SUBS $4, R22
	BGE quartets
remain:
	ADDS $4, R22
	BEQ save
	CMP $1, R22
	BEQ small1
	CMP $2, R22
	BEQ small2
	MOVBU 2(R23), R12
	MOVHU.P 3(R23), R13
	ORR R12<<16, R13, R13
	FMOVD R13, F16
	BAG3
	B dot
small2:
	MOVHU.P 2(R23), R13
	FMOVD R13, F16
	BAG2
	B dot
small1:
	MOVBU.P 1(R23), R13
	FMOVD R13, F16
	BAG1
dot:
	WORD $0x4f90e280
save:
	VST1 [V0.S4], (R11)
	SUBS $1, R9
	BNE rowsplit
	MOVD R23, R3
	MOVD R16, R20
	B nextclass
literal:
	SUB $0xf700, R8
	AND $3, R8, R10
	AND $65532, R8
	ADD R8, R3, R19
	CBZ R10, one
	CMP $1, R10
	BEQ two
	CMP $2, R10
	BEQ three
	FMOVS.P 4(R19), F17
	BAG_STREAM(row4,loop4,last4,BAG4)
three:
	MOVBU 2(R19), R12
	MOVHU.P 3(R19), R13
	ORR R12<<16, R13, R13
	FMOVD R13, F17
	BAG_STREAM(row3,loop3,last3,BAG3)
two:
	MOVHU.P 2(R19), R13
	FMOVD R13, F17
	BAG_STREAM(row2,loop2,last2,BAG2)
one:
	MOVBU.P 1(R19), R13
	FMOVD R13, F17
	BAG_STREAM(row1,loop1,last1,BAG1)
advance:
	MOVD R19, R3
nextclass:
	SUBS $1, R6
	BNE group
done:
	RET
