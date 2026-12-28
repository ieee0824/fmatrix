//go:build arm.6 && !purego

#include "textflag.h"

// Aligned B: expand four input words in registers. Save the last pair
// from R5 first, before assigning the first output word to that register.
// Each SXTB16 uses ROR 0 or 8. Store (0,2), (1,3), (4,6), (5,7)...
#define UNPACK16 \
	MOVM.IA.W (R1),[R2-R5]; \
	WORD $0xe68fc075; WORD $0xe68fe475; \
	WORD $0xe68f5072; WORD $0xe68f6472; \
	WORD $0xe68f7073; WORD $0xe68f8473; \
	WORD $0xe68f9074; WORD $0xe68fb474; \
	MOVM.IA.W [R5-R9,R11,R12,R14],(R0)

// Odd or halfword-aligned B: signed byte loads and two PKHBT LSL #16.
// Only read bytes inside the caller's exact 128-byte vector.
#define UNPACK4 \
	MOVB.P 1(R1),R2; MOVB.P 1(R1),R3; \
	MOVB.P 1(R1),R4; MOVB.P 1(R1),R5; \
	WORD $0xe6822814; WORD $0xe6833815; \
	MOVM.IA.W [R2,R3],(R0)

TEXT ·buildARM(SB),NOSPLIT,$4-8
	MOVW $w+0(FP),R2
	MOVM.IA (R2),[R0,R1]
	TST $3,R1
	BNE unaligned
	UNPACK16; UNPACK16; UNPACK16; UNPACK16
	UNPACK16; UNPACK16; UNPACK16; UNPACK16
	RET
unaligned:
	MOVW $16,R6
bytes:
	UNPACK4; UNPACK4
	SUB.S $1,R6
	BNE bytes
	RET

// A group of four rows shares the right pair R11,R12. R6-R9 supply
// four left words. R14 is the temporary even pair. Keep the odd pair
// in each source register until its matching accumulator is ready.
// The first group of columns starts R2-R5 with SMUAD (Ra=15). Later
// groups use SMLAD. R10 is Go's g and R14 is saved by the prologue.
#define TILE(e0,e1,e2,e3) \
	MOVM.IA.W (R0),[R6-R9]; \
	MOVM.IA.W (R1),[R11,R12]; \
	WORD $0xe68fe076; WORD $0xe68f6476; \
	WORD e0; \
	WORD $0xe68fe077; WORD $0xe68f7477; \
	WORD e1; \
	WORD $0xe68fe078; WORD $0xe7022c16; \
	WORD e2; \
	WORD $0xe68fe079; WORD $0xe7033c17; \
	WORD e3; \
	WORD $0xe68f8478; WORD $0xe68f9479; \
	WORD $0xe7044c18; WORD $0xe7055c19
#define FIRST TILE($0xe702fb1e,$0xe703fb1e,$0xe704fb1e,$0xe705fb1e)
#define NEXT TILE($0xe7022b1e,$0xe7033b1e,$0xe7044b1e,$0xe7055b1e)
#define FOUR NEXT; NEXT; NEXT; NEXT

// For the remaining one to three complete rows, load eight input bytes
// at a time and maintain two independent sums until the final store.
#define SINGLE(e,o) \
	MOVM.IA.W (R0),[R4,R5]; \
	MOVM.IA.W (R1),[R6-R9]; \
	WORD $0xe68fe074; WORD $0xe68f4474; WORD e; \
	WORD $0xe68fe075; WORD o; WORD $0xe68f5475; \
	WORD $0xe70bb81e; WORD $0xe70cc915
#define BEGIN SINGLE($0xe70bf61e,$0xe70cf714)
#define AGAIN SINGLE($0xe70bb61e,$0xe70cc714)
#define MORE AGAIN; AGAIN; AGAIN; AGAIN

TEXT ·scanARM(SB),NOSPLIT,$8-16
	MOVW $a+0(FP),R6
	MOVM.IA (R6),[R0-R3]
	BIC.S $3,R3,R4
	BEQ tail
	ADD R4<<7,R0,R7
	MOVW R7,end-8(SP)
	MOVW R2,out-4(SP)
tiles:
	FIRST; NEXT; NEXT; NEXT
	FOUR; FOUR; FOUR; FOUR
	FOUR; FOUR; FOUR
	MOVW end-8(SP),R7
	MOVW out-4(SP),R6
	SUB $256,R1
	CMP R7,R0
	MOVM.IA.W [R2-R5],(R6)
	MOVW R6,out-4(SP)
	BLO tiles

	MOVW R6,R2
	MOVW m+12(FP),R3
	AND.S $3,R3
	BEQ done
tail:
	BEGIN; AGAIN; AGAIN; AGAIN
	MORE; MORE; MORE
	SUB $256,R1
	SUB.S $1,R3
	ADD R12,R11
	MOVW.P R11,4(R2)
	BNE tail
done:
	RET
