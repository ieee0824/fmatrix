//go:build arm.6 && armprobe && paintprobe && zerofastprobe && !purego

#include "textflag.h"

// R0 walks dst, R1 is B, R2 walks the packed left matrix. LDR reads
// one complete signed-byte quartet into each of R5 (left), R6 (right)
// and optionally R7 (color). SXTB16 and SXTAB16, with rotations 0 and
// 8, keep lanes (0,2) in R8 and (1,3) in R9. No instruction below
// changes NZCV between testing a color and the last conditional add.
// With at most three terms, each signed halfword is in [-384,381].
#define PICK_SUM2 \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476
#define PICK_SUM3 \
	PICK_SUM2; WORD $0x16888077; WORD $0x16899477

// SXTH R5,R8 and SXTH R6,R9 recover the two low halfwords. ASR
// recovers the upper two. The register list is in output lane order.
#define PICK_STORE \
	WORD $0xe6bf5078; WORD $0xe6bf6079; \
	MOVW R8->16,R8; MOVW R9->16,R9; \
	MOVM.IA.W [R5,R6,R8,R9],(R0)

// One aligned load of three words holds four 24-bit records:
// R4 = X0 Y0 C0 X1, R11 = Y1 C1 X2 Y2, R12 = C2 X3 Y3 C3.
// Mask a field in place, letting LDR's shifter convert the masked
// byte to a word offset (LSL 2, LSR 6, or LSR 14).
#define PICK24_A \
	AND $255,R4,R5; AND $0xff00,R4,R6; \
	WORD $0xe7915105; WORD $0xe7916326
#define PICK24_B \
	MOVW R4>>24,R5; AND $255,R11,R6; \
	WORD $0xe7915105; WORD $0xe7916106
#define PICK24_C \
	AND $0xff0000,R11,R5; MOVW R11>>24,R6; \
	WORD $0xe7915725; WORD $0xe7916106
#define PICK24_D \
	AND $0xff00,R12,R5; AND $0xff0000,R12,R6; \
	WORD $0xe7915325; WORD $0xe7916726

TEXT ·pickZero24ARM(SB),NOSPLIT,$0-16
	MOVW dst+0(FP),R0
	MOVW b+4(FP),R1
	MOVW code+8(FP),R2
	MOVW groups+12(FP),R3
pick24:
	MOVM.IA.W (R2),[R4,R11,R12]
	TST $0xff0000,R4
	TST.EQ $0xff00,R11
	TST.EQ $255,R12
	TST.EQ $0xff000000,R12
	BNE pick24Color
	PICK24_A
	PICK_SUM2
	PICK_STORE
	PICK24_B
	PICK_SUM2
	PICK_STORE
	PICK24_C
	PICK_SUM2
	PICK_STORE
	PICK24_D
	PICK_SUM2
	PICK_STORE
	SUB.S $1,R3
	BNE pick24
	RET
pick24Color:
	PICK24_A
	AND.S $0xff0000,R4,R7
	WORD $0x17917727 // LDRNE R7,[R1,R7,LSR #14]
	PICK_SUM3
	PICK_STORE
	PICK24_B
	AND.S $0xff00,R11,R7
	WORD $0x17917327 // LDRNE R7,[R1,R7,LSR #6]
	PICK_SUM3
	PICK_STORE
	PICK24_C
	AND.S $255,R12,R7
	WORD $0x17917107 // LDRNE R7,[R1,R7,LSL #2]
	PICK_SUM3
	PICK_STORE
	PICK24_D
	MOVW.S R12>>24,R7
	WORD $0x17917107
	PICK_SUM3
	PICK_STORE
	SUB.S $1,R3
	BNE pick24
	RET

// Every aligned word has two 6/6/4 records. Shift into byte-offset
// bits [2,7] and mask with 0xfc. R3 and R11 are the right and color
// bases. The nonempty frame saves LR so R14 can count pairs.
#define PICK16_A \
	AND R4<<2,R12,R5; AND R4>>4,R12,R6; \
	WORD $0xe7915005; WORD $0xe7936006
#define PICK16_B \
	AND R4>>14,R12,R5; AND R4>>20,R12,R6; \
	WORD $0xe7915005; WORD $0xe7936006

TEXT ·pickZero16ARM(SB),NOSPLIT,$4-24
	MOVW dst+0(FP),R0
	MOVW b+4(FP),R1
	MOVW code+8(FP),R2
	MOVW right+12(FP),R3
	MOVW color+16(FP),R11
	MOVW groups+20(FP),R14
	MOVW $252,R12
pick16:
	MOVW.P 4(R2),R4
	TST $0xf000,R4
	TST.EQ $0xf0000000,R4
	BNE pick16Color
	PICK16_A
	PICK_SUM2
	PICK_STORE
	PICK16_B
	PICK_SUM2
	PICK_STORE
	SUB.S $1,R14
	BNE pick16
	RET
pick16Color:
	PICK16_A
	AND.S $0xf000,R4,R7
	WORD $0x179b7527 // LDRNE R7,[R11,R7,LSR #10]
	PICK_SUM3
	PICK_STORE
	PICK16_B
	MOVW.S R4>>28,R7
	WORD $0x179b7107 // LDRNE R7,[R11,R7,LSL #2]
	PICK_SUM3
	PICK_STORE
	SUB.S $1,R14
	BNE pick16
	RET
