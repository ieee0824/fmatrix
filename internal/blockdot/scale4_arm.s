//go:build arm.6 && armprobe && !purego

#include "textflag.h"

// Load four signed bytes and widen-add into two register pairs.
#define ONES1 \
	MOVHU.P 2(R2), R11; WORD $0xe790b10b; \
	WORD $0xe688807b; WORD $0xe689947b

TEXT ·scalePositions4(SB),NOSPLIT,$4-20
	MOVW b+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW col+8(FP), R2
	MOVW sizes+12(FP), R3
	MOVW m+16(FP), R8
	ADD R8<<4, R1, R8
	MOVW R8, end-4(SP)
row:
	MOVW.P 4(R3), R14
	MOVW R14>>8, R14
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	MOVW $0, R7
	CMP $0, R14
	BEQ write
chunk:
	CMP $256, R14
	MOVW.LS R14, R12
	MOVW.HI $256, R12
	SUB R12, R14
	MOVW $0, R8
	MOVW $0, R9
	SUB.S $4, R12
	BLT tail
four:
	ONES1
	ONES1
	ONES1
	ONES1
	SUB.S $4, R12
	BGE four
tail:
	ADD.S $4, R12
	BEQ finish
one:
	ONES1
	SUB.S $1, R12
	BNE one
finish:
	// Read the signed coefficient from the header of this row.
	MOVB -4(R3), R11
	WORD $0xe104488b
	WORD $0xe105598b
	WORD $0xe10668cb
	WORD $0xe10779cb
	CMP $0, R14
	BNE chunk
write:
	MOVM.IA.W [R4-R7], (R1)
	MOVW end-4(SP), R8
	CMP R8, R1
	BNE row
	RET

DATA ·quadMasks<>+0(SB)/4, $0x00000000
DATA ·quadMasks<>+4(SB)/4, $0x00000001
DATA ·quadMasks<>+8(SB)/4, $0x00000100
DATA ·quadMasks<>+12(SB)/4, $0x00000101
DATA ·quadMasks<>+16(SB)/4, $0x00010000
DATA ·quadMasks<>+20(SB)/4, $0x00010001
DATA ·quadMasks<>+24(SB)/4, $0x00010100
DATA ·quadMasks<>+28(SB)/4, $0x00010101
DATA ·quadMasks<>+32(SB)/4, $0x01000000
DATA ·quadMasks<>+36(SB)/4, $0x01000001
DATA ·quadMasks<>+40(SB)/4, $0x01000100
DATA ·quadMasks<>+44(SB)/4, $0x01000101
DATA ·quadMasks<>+48(SB)/4, $0x01010000
DATA ·quadMasks<>+52(SB)/4, $0x01010001
DATA ·quadMasks<>+56(SB)/4, $0x01010100
DATA ·quadMasks<>+60(SB)/4, $0x01010101
GLOBL ·quadMasks<>(SB), RODATA|NOPTR, $64

// Pack two raw 4-byte rows into four signed halfword pairs. A successful
// column load always fits in this segment, even at an unaligned span.
#define PACK_DOT \
	WORD $0xe6879818; WORD $0xe688b857; \
	WORD $0xe68f7079; WORD $0xe68f8479; \
	WORD $0xe68f907b; WORD $0xe68fb47b; \
	WORD $0xe703371e; WORD $0xe704481e; WORD $0xe705591e; WORD $0xe7066b1e


#define MASK_START \
	MOVHU.P 2(R1), R12; AND $15, R12, R8; BIC $15, R12, R0; \
	MOVW b+0(FP), R9; ADD R9, R0

#define MASK_MAC \
	MOVW value-16(SP), R9; MUL R9, R12, R12; \
	MOVW (R0), R7; MOVW 8(R0), R8; WORD $0xe68fe07c; PACK_DOT; \
	MOVW 4(R0), R7; MOVW 12(R0), R8; WORD $0xe68fe47c; PACK_DOT

TEXT ·scaleMasks4(SB),NOSPLIT,$16-24
	MOVW dst+4(FP), R8
	MOVW R8, out-4(SP)
	MOVW m+16(FP), R9
	ADD R9<<4, R8, R9
	MOVW R9, end-8(SP)
	MOVW col+8(FP), R1
	MOVW sizes+12(FP), R8
	MOVW R8, head-12(SP)
row:
	MOVW head-12(SP), R8
	MOVW.P 4(R8), R9
	MOVW R8, head-12(SP)
	AND $255, R9, R8
	MOVW R8, value-16(SP)
	MOVW R9>>8, R2
	MOVW $0, R3
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0, R6
	CMP $0, R2
	BEQ output
	MOVW rule+20(FP), R8
	CMP $1, R8
	BNE multiply
table:
	MASK_START
	MOVW $·quadMasks<>(SB), R14
	WORD $0xe79ec108 // LDR R12,[R14,R8,LSL #2]
	MASK_MAC
	SUB.S $1, R2
	BNE table
	B output
multiply:
	MASK_START
	MOVW $0x204081, R9
	MUL R9, R8, R12
	MOVW $0x01010101, R9
	AND R9, R12
	MASK_MAC
	SUB.S $1, R2
	BNE multiply
output:
	MOVW out-4(SP), R8
	MOVM.IA.W [R3-R6], (R8)
	MOVW R8, out-4(SP)
	MOVW end-8(SP), R9
	CMP R8, R9
	BNE row
	RET
