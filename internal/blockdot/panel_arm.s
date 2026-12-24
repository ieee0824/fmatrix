//go:build arm.6 && !purego

#include "textflag.h"

// R0 = right table or raw four-byte rows, R1 = left, R2 = count.
// The four accumulators remain in R3-R6 for the entire dot product.
#define INIT \
	MOVW b+0(FP), R0; \
	MOVW $0, R3; \
	MOVW $0, R4; \
	MOVW $0, R5; \
	MOVW $0, R6
#define FINISH \
	MOVW dst+12(FP), R0; \
	MOVM.IA [R3-R6], (R0); \
	RET

// R14 contains two signed weights. R7,R8,R9,R11 each contain two
// signed right values for a different destination. SMLAD in each lane.
#define ACC4 \
	WORD $0xe703371e; \
	WORD $0xe704481e; \
	WORD $0xe705591e; \
	WORD $0xe7066b1e
#define WEIGHT4 \
	WORD $0xe68ee41e; \
	WORD $0xe68fe07e

// CSR4 shifts the 16-bit column index, reads a word, sign-extends
// even and odd bytes, then uses SMLABB or SMLABT with the same weight.
#define CSR4_R7 \
	MOVW R7>>16, R12; \
	WORD $0xe790c10c; \
	WORD $0xe68fe07c; \
	WORD $0xe68fc47c; \
	WORD $0xe1033e87; \
	WORD $0xe1044c87; \
	WORD $0xe1055ec7; \
	WORD $0xe1066cc7
#define CSR4_R8 \
	MOVW R8>>16, R12; \
	WORD $0xe790c10c; \
	WORD $0xe68fe07c; \
	WORD $0xe68fc47c; \
	WORD $0xe1033e88; \
	WORD $0xe1044c88; \
	WORD $0xe1055ec8; \
	WORD $0xe1066cc8
#define CSR4_R9 \
	MOVW R9>>16, R12; \
	WORD $0xe790c10c; \
	WORD $0xe68fe07c; \
	WORD $0xe68fc47c; \
	WORD $0xe1033e89; \
	WORD $0xe1044c89; \
	WORD $0xe1055ec9; \
	WORD $0xe1066cc9
#define CSR4_R11 \
	MOVW R11>>16, R12; \
	WORD $0xe790c10c; \
	WORD $0xe68fe07c; \
	WORD $0xe68fc47c; \
	WORD $0xe1033e8b; \
	WORD $0xe1044c8b; \
	WORD $0xe1055ecb; \
	WORD $0xe1066ccb

TEXT ·dotCSR4(SB),NOSPLIT,$4-16
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	MOVM.IA.W (R1), [R7-R9,R11]
	CSR4_R7
	CSR4_R8
	CSR4_R9
	CSR4_R11
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ done
one:
	MOVW.P 4(R1), R7
	CSR4_R7
	SUB.S $1, R2
	BNE one
done:
	FINISH

#define PAIR4 \
	MOVW.P 4(R1), R14; \
	MOVW R14>>18, R12; \
	ADD R12<<4, R0, R12; \
	MOVM.IA (R12), [R7-R9,R11]; \
	WEIGHT4; \
	ACC4

TEXT ·dotPairs4(SB),NOSPLIT,$4-16
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	PAIR4
	PAIR4
	PAIR4
	PAIR4
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ done
one:
	PAIR4
	SUB.S $1, R2
	BNE one
done:
	FINISH

// PKHBT and PKHTB interleave the two raw rows in one register pair.
// SXTB16 with rotations 0 and 8 forms four signed halfword pairs.
#define DIRECT4 \
	MOVW.P 4(R1), R14; \
	ADD R14>>16, R0, R12; \
	MOVM.IA (R12), [R7,R8]; \
	WORD $0xe6879818; \
	WORD $0xe688b857; \
	WORD $0xe68f7079; \
	WORD $0xe68f8479; \
	WORD $0xe68f907b; \
	WORD $0xe68fb47b; \
	WEIGHT4; \
	ACC4

TEXT ·dotDirect4(SB),NOSPLIT,$4-16
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	DIRECT4
	DIRECT4
	DIRECT4
	DIRECT4
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ done
one:
	DIRECT4
	SUB.S $1, R2
	BNE one
done:
	FINISH

#define DENSE4 \
	MOVW.P 4(R1), R12; \
	WORD $0xe68fe07c; \
	MOVM.IA.W (R0), [R7-R9,R11]; \
	ACC4; \
	WORD $0xe68fe47c; \
	MOVM.IA.W (R0), [R7-R9,R11]; \
	ACC4

TEXT ·dotDense4(SB),NOSPLIT,$4-16
	INIT
	MOVW row+4(FP), R1
	MOVW groups+8(FP), R2
again:
	DENSE4
	DENSE4
	DENSE4
	DENSE4
	SUB.S $1, R2
	BNE again
	FINISH

// Pack the raw rows R4,R5 using the same PKH and SXTB16 sequence.
// R8,R9,R11,R12 hold four packed words in logical column order.
#define TABLE4 \
	WORD $0xe6846815; \
	WORD $0xe6857854; \
	WORD $0xe68f8076; \
	WORD $0xe68f9476; \
	WORD $0xe68fb077; \
	WORD $0xe68fc477; \
	MOVM.IA.W [R8,R9,R11,R12], (R2)

TEXT ·tableDense4(SB),NOSPLIT|NOFRAME,$0-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R2
	MOVW n+8(FP), R3
dense:
	MOVW (R0), R4
	MOVW 8(R0), R5
	TABLE4
	MOVW 4(R0), R4
	MOVW 12(R0), R5
	TABLE4
	ADD $16, R0
	SUB.S $1, R3
	BNE dense
	RET

TEXT ·tableNear4(SB),NOSPLIT|NOFRAME,$0-16
	MOVW x+0(FP), R0
	MOVW y+4(FP), R1
	MOVW dst+8(FP), R2
	MOVW n+12(FP), R3
near:
	MOVW.P 4(R0), R4
	MOVW.P 4(R1), R5
	TABLE4
	SUB.S $1, R3
	BNE near
	RET

TEXT ·tableShared4(SB),NOSPLIT|NOFRAME,$0-16
	MOVW x+0(FP), R0
	MOVW pairs+4(FP), R1
	MOVW dst+8(FP), R2
	MOVW n+12(FP), R3
shared:
	MOVM.IA.W (R1), [R4,R5]
	WORD $0xe7904104
	WORD $0xe7905105
	TABLE4
	SUB.S $1, R3
	BNE shared
	RET

// The high halfword is already an 8-byte step into the table.
// LDM (without writeback) loads odd lanes into R12 and even into LR.
#define INDEX4_R7 \
	ADD R7>>16, R0, R12; \
	MOVM.IA (R12), [R12,R14]; \
	WORD $0xe1033e87; \
	WORD $0xe1044c87; \
	WORD $0xe1055ec7; \
	WORD $0xe1066cc7
#define INDEX4_R8 \
	ADD R8>>16, R0, R12; \
	MOVM.IA (R12), [R12,R14]; \
	WORD $0xe1033e88; \
	WORD $0xe1044c88; \
	WORD $0xe1055ec8; \
	WORD $0xe1066cc8
#define INDEX4_R9 \
	ADD R9>>16, R0, R12; \
	MOVM.IA (R12), [R12,R14]; \
	WORD $0xe1033e89; \
	WORD $0xe1044c89; \
	WORD $0xe1055ec9; \
	WORD $0xe1066cc9
#define INDEX4_R11 \
	ADD R11>>16, R0, R12; \
	MOVM.IA (R12), [R12,R14]; \
	WORD $0xe1033e8b; \
	WORD $0xe1044c8b; \
	WORD $0xe1055ecb; \
	WORD $0xe1066ccb

TEXT ·dotOffsetCSR4(SB),NOSPLIT,$4-16
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	MOVM.IA.W (R1), [R7-R9,R11]
	INDEX4_R7
	INDEX4_R8
	INDEX4_R9
	INDEX4_R11
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ done
one:
	MOVW.P 4(R1), R7
	INDEX4_R7
	SUB.S $1, R2
	BNE one
done:
	FINISH

// Same address calculation for pairs with a 16-byte step.
#define OFFSET4 \
	MOVW.P 4(R1), R14; \
	ADD R14>>16, R0, R12; \
	MOVM.IA (R12), [R7-R9,R11]; \
	WEIGHT4; \
	ACC4

TEXT ·dotOffsetPairs4(SB),NOSPLIT,$4-16
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	OFFSET4
	OFFSET4
	OFFSET4
	OFFSET4
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ done
one:
	OFFSET4
	SUB.S $1, R2
	BNE one
done:
	FINISH

// SXTB16 with rotations 8 and 0 puts odd lanes first.
#define FORMCSR \
	MOVW.P 4(R0), R4; \
	WORD $0xe68f3474; \
	WORD $0xe68f4074; \
	MOVM.IA.W [R3-R4], (R1)

TEXT ·tableCSR4(SB),NOSPLIT|NOFRAME,$0-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW n+8(FP), R2
again:
	FORMCSR
	FORMCSR
	FORMCSR
	FORMCSR
	SUB.S $1, R2
	BNE again
	RET

// Consume exceptions first. R0 is still the table base at the end
// of OFFSET4. Move to the first dense slot and keep R3-R6 live, so
// there is no intermediate vector in memory or second accumulator.
TEXT ·dotPatch4(SB),NOSPLIT,$4-28
	INIT
	MOVW items+4(FP), R1
	MOVW count+8(FP), R2
	SUB.S $4, R2
	BLT rest
many:
	OFFSET4
	OFFSET4
	OFFSET4
	OFFSET4
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ dense
one:
	OFFSET4
	SUB.S $1, R2
	BNE one
dense:
	MOVW first+24(FP), R12
	ADD R12<<4, R0
	MOVW row+16(FP), R1
	MOVW groups+20(FP), R2
again:
	DENSE4
	DENSE4
	DENSE4
	DENSE4
	SUB.S $1, R2
	BNE again
	FINISH

// One right table serves the entire matrix. The local cursors advance
// independently. None of the optional arrays is dereferenced until a
// descriptor selects it. R10 stays reserved for g.
TEXT ·streamRows4(SB),NOSPLIT,$24-28
	MOVW dst+4(FP), R0
	MOVW R0, out-4(SP)
	MOVW m+24(FP), R2
	ADD R2<<4, R0, R2
	MOVW R2, limit-8(SP)
	MOVW desc+8(FP), R1
	MOVW R1, headers-12(SP)
	MOVW items+12(FP), R1
	MOVW R1, sparse-16(SP)
	MOVW row+16(FP), R1
	MOVW R1, weights-20(SP)
	MOVW extras+20(FP), R1
	MOVW R1, counts-24(SP)
next:
	INIT
	MOVW headers-12(SP), R1
	MOVW.P 4(R1), R2
	MOVW R1, headers-12(SP)
	CMP $0, R2
	BEQ emit
	BGT positions
	TST $0x40000000, R2
	BEQ implicit
	MOVW counts-24(SP), R1
	MOVW.P 4(R1), R2
	MOVW R1, counts-24(SP)
positions:
	MOVW sparse-16(SP), R1
	SUB.S $4, R2
	BLT rest
many:
	OFFSET4
	OFFSET4
	OFFSET4
	OFFSET4
	SUB.S $4, R2
	BGE many
rest:
	ADD.S $4, R2
	BEQ seen
one:
	OFFSET4
	SUB.S $1, R2
	BNE one
seen:
	MOVW R1, sparse-16(SP)
	MOVW headers-12(SP), R1
	MOVW -4(R1), R2
	CMP $0, R2
	BGE emit
implicit:
	// Isolate bits 16..27 before scaling. A full 4096-slot range
	// sets bit 12 in the length, which must not enter the address.
	MOVW R2<<4, R12
	MOVW R12>>20, R12
	ADD R12<<4, R0
	// The low half is length minus one for each nonfinal run.
	// A remainder of -1 requests
	// another run. An explicit rotate by zero selects UXTH.
	MOVHU R2@>0, R2
	MOVW weights-20(SP), R1
again:
	DENSE4
	DENSE4
	DENSE4
	DENSE4
	SUB.S $8, R2
	BGT again
	BLT more
	MOVW R1, weights-20(SP)
emit:
	MOVW out-4(SP), R1
	MOVM.IA.W [R3-R6], (R1)
	MOVW R1, out-4(SP)
	MOVW limit-8(SP), R2
	CMP R2, R1
	BNE next
	RET
more:
	// R0 and R1 point just past the previous range. Skip only
	// in the right table. The left ranges are consecutive.
	MOVW counts-24(SP), R12
	MOVW.P 4(R12), R2
	MOVW R12, counts-24(SP)
	ADD R2>>16, R0
	MOVHU R2@>0, R2
	B again

// Full-matrix controls use exactly the single-row arithmetic above.
// R0 and R1 are live across consecutive sparse rows. Their output
// cursor and inclusive prefix counts stay on the local stack.
TEXT ·denseRows4(SB),NOSPLIT,$8-20
#define ROWSETUP \
	MOVW dst+4(FP), R7; \
	MOVW R7, out-4(SP); \
	MOVW m+16(FP), R2; \
	ADD R2<<4, R7, R2; \
	MOVW R2, limit-8(SP)
#define ROWEND \
	MOVW out-4(SP), R7; \
	MOVM.IA.W [R3-R6], (R7); \
	MOVW R7, out-4(SP); \
	MOVW limit-8(SP), R2; \
	CMP R2, R7; \
	BNE next; \
	RET

	ROWSETUP
	MOVW row+8(FP), R1
next:
	INIT
	MOVW groups+12(FP), R2
again:
	DENSE4
	DENSE4
	DENSE4
	DENSE4
	SUB.S $1, R2
	BNE again
	ROWEND

#define FOURCSR4 \
	MOVM.IA.W (R1), [R7-R9,R11]; \
	CSR4_R7; CSR4_R8; CSR4_R9; CSR4_R11
#define ONECSR4 \
	MOVW.P 4(R1), R7; \
	CSR4_R7
#define FOURINDEX4 \
	MOVM.IA.W (R1), [R7-R9,R11]; \
	INDEX4_R7; INDEX4_R8; INDEX4_R9; INDEX4_R11
#define ONEINDEX4 \
	MOVW.P 4(R1), R7; \
	INDEX4_R7
#define FOURPAIR4 PAIR4; PAIR4; PAIR4; PAIR4
#define FOUROFFSET4 OFFSET4; OFFSET4; OFFSET4; OFFSET4
#define FOURDIRECT4 DIRECT4; DIRECT4; DIRECT4; DIRECT4

TEXT ·csrRows4(SB),NOSPLIT,$16-20
#define SPARSEROWS(BLOCK, TAIL) \
	ROWSETUP; \
	MOVW b+0(FP), R0; \
	MOVW items+8(FP), R1; \
	MOVW ends+12(FP), R7; \
	MOVW R7, cursor-12(SP); \
	MOVW $0, R7; \
	MOVW R7, prev-16(SP); \
next: \
	MOVW $0, R3; \
	MOVW $0, R4; \
	MOVW $0, R5; \
	MOVW $0, R6; \
	MOVW cursor-12(SP), R7; \
	MOVW.P 4(R7), R2; \
	MOVW R7, cursor-12(SP); \
	MOVW prev-16(SP), R8; \
	MOVW R2, prev-16(SP); \
	SUB.S R8, R2; \
	BEQ done; \
	SUB.S $4, R2; \
	BLT rest; \
many: \
	BLOCK; \
	SUB.S $4, R2; \
	BGE many; \
rest: \
	ADD.S $4, R2; \
	BEQ done; \
one: \
	TAIL; \
	SUB.S $1, R2; \
	BNE one; \
done: \
	ROWEND

	SPARSEROWS(FOURCSR4, ONECSR4)

TEXT ·indexRows4(SB),NOSPLIT,$16-20
	SPARSEROWS(FOURINDEX4, ONEINDEX4)

TEXT ·offsetRows4(SB),NOSPLIT,$16-20
	SPARSEROWS(FOUROFFSET4, OFFSET4)

TEXT ·pairRows4(SB),NOSPLIT,$16-20
	SPARSEROWS(FOURPAIR4, PAIR4)

TEXT ·directRows4(SB),NOSPLIT,$16-20
	SPARSEROWS(FOURDIRECT4, DIRECT4)
