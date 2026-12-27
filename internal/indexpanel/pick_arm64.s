//go:build arm64 && !purego && (!armprobe || paintprobe)

#include "textflag.h"

// An absent colour addresses exactly four zero bytes. Mixed groups use
// a conditional select on the base, not a conditional out-of-range load.
DATA pickZero<>+0(SB)/4, $0
GLOBL pickZero<>(SB), RODATA|NOPTR, $4

// Four row sums. The two operands occupy S[0] of V0..3 and V4..7.
// SADDL Vd.8H,Vd.8B,V(d+4).8B. Only the low four lanes survive.
#define PICK_SUMS \
	WORD $0x0e240000; WORD $0x0e250021; \
	WORD $0x0e260042; WORD $0x0e270063

#define PICK_COLOUR(index,f) \
	CMP $0,index; CSEL EQ,R8,R4,R16; FMOVS (R16)(index<<2),f

// SADDW Vd.8H,Vd.8H,V(d+8).8B. Skip all colour work on a plain block.
#define PICK_END(plain,again) \
	PICK_COLOUR(R10,F8); PICK_COLOUR(R11,F9); \
	PICK_COLOUR(R12,F10); PICK_COLOUR(R13,F11); \
	WORD $0x0e281000; WORD $0x0e291021; \
	WORD $0x0e2a1042; WORD $0x0e2b1063; \
plain: \
	VSXTL V0.H4,V0.S4; VSXTL V1.H4,V1.S4; \
	VSXTL V2.H4,V2.S4; VSXTL V3.H4,V3.S4; \
	FSTPQ.P (F0,F1),32(R0); FSTPQ.P (F2,F3),32(R0); \
	SUBS $1,R5; BNE again; RET

#define PICK_ANY \
	ORR R10,R11,R16; ORR R12,R13,R17; ORR R16,R17,R16

#define PICK_BYTE(off,l,r,z) \
	MOVBU off(R1),R16; MOVBU (off+1)(R1),R17; MOVBU (off+2)(R1),z; \
	FMOVS (R2)(R16<<2),l; FMOVS (R3)(R17<<2),r

#define PICK_664(pos,l,r) \
	UBFX $pos,R9,$6,R16; UBFX $(pos+6),R9,$6,R17; \
	FMOVS (R2)(R16<<2),l; FMOVS (R3)(R17<<2),r

#define PICK_FIELDS(off,l,r,z) \
	MOVHU off(R1),R9; AND R14,R9,R16; LSR R6,R9,R17; \
	AND R15,R17,R17; LSR R7,R9,z; \
	FMOVS (R2)(R16<<2),l; FMOVS (R3)(R17<<2),r

TEXT ·pickRowsAsm(SB),NOSPLIT,$0-64
	MOVD dst+0(FP),R0
	MOVD code+8(FP),R1
	MOVD left+16(FP),R2
	MOVD right+24(FP),R3
	MOVD colour+32(FP),R4
	MOVD blocks+40(FP),R5
	MOVD lb+48(FP),R6
	MOVD rb+56(FP),R7
	MOVD $pickZero<>(SB),R8
	CMP $8,R6
	BEQ byteRows
	CMP $6,R6
	BNE fields
	CMP $6,R7
	BNE fields
packedRows:
	MOVD.P 8(R1),R9
	PICK_664(0,F0,F4)
	PICK_664(16,F1,F5)
	PICK_664(32,F2,F6)
	PICK_664(48,F3,F7)
	PICK_SUMS
	TST $0xf000f000f000f000,R9
	BEQ packedPlain
	UBFX $12,R9,$4,R10
	UBFX $28,R9,$4,R11
	UBFX $44,R9,$4,R12
	LSR $60,R9,R13
	PICK_END(packedPlain,packedRows)
byteRows:
	PICK_BYTE(0,F0,F4,R10)
	PICK_BYTE(3,F1,F5,R11)
	PICK_BYTE(6,F2,F6,R12)
	PICK_BYTE(9,F3,F7,R13)
	ADD $12,R1
	PICK_SUMS
	PICK_ANY
	CBZ R16,bytePlain
	PICK_END(bytePlain,byteRows)
fields:
	MOVD $1,R16
	LSL R6,R16,R14
	SUB $1,R14
	LSL R7,R16,R15
	SUB $1,R15
	ADD R6,R7,R7
fieldRows:
	PICK_FIELDS(0,F0,F4,R10)
	PICK_FIELDS(2,F1,F5,R11)
	PICK_FIELDS(4,F2,F6,R12)
	PICK_FIELDS(6,F3,F7,R13)
	ADD $8,R1
	PICK_SUMS
	PICK_ANY
	CBZ R16,fieldPlain
	PICK_END(fieldPlain,fieldRows)
