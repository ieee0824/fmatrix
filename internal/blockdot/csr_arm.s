//go:build arm.6 && !purego

#include "textflag.h"

// Four bytes at once: UQSUB8 gives sat(v-1), then USADA8 sums
// |v-sat(v-1)|, which is one precisely where the byte is nonzero.
TEXT ·count32(SB),NOSPLIT,$4-12
	MOVW src+0(FP), R0
	MOVW groups+4(FP), R1
	MOVW $0x01010101, R2
	MOVW $0, R3
count:
	MOVM.IA.W (R0), [R4-R9,R11,R12]
	WORD $0xe664eff2
	WORD $0xe783341e
	WORD $0xe665eff2
	WORD $0xe783351e
	WORD $0xe666eff2
	WORD $0xe783361e
	WORD $0xe667eff2
	WORD $0xe783371e
	WORD $0xe668eff2
	WORD $0xe783381e
	WORD $0xe669eff2
	WORD $0xe783391e
	WORD $0xe66beff2
	WORD $0xe7833b1e
	WORD $0xe66ceff2
	WORD $0xe7833c1e
	SUB.S $1, R1
	BNE count
	MOVW R3, ret+8(FP)
	RET

// PKHBTNE followed by STRNE with auto-increment. Index R3 is
// relative to the start of the current 65536-column range.
#define EMIT \
	MOVB.P 1(R0), R4; \
	CMP $0, R4; \
	WORD $0x16844813; \
	WORD $0x14814004; \
	ADD SLOT_STEP, R3

#define EMITTER ·emit8
#define SLOT_STEP $1
#include "emit_csr_arm.h"
#undef EMITTER
#undef SLOT_STEP

#define EMITTER ·emit8Panel
#define SLOT_STEP $8
#include "emit_csr_arm.h"
#undef EMITTER
#undef SLOT_STEP

// Three instructions per item in each group of eight. The upper
// halfword is the unsigned position, and SMLABB reads the lower one.
#define ITEM(v,op) \
	MOVW v>>16, R14; \
	WORD $0xe190e0de; \
	WORD op

TEXT ·dotCSR(SB),NOSPLIT,$4-16
	MOVW x+0(FP), R0
	MOVW row+4(FP), R1
	MOVW n+8(FP), R2
	MOVW $0, R3
	SUB.S $8, R2
	BLT tail
big:
	MOVM.IA.W (R1), [R4-R9,R11,R12]
	ITEM(R4,$0xe1033e84)
	ITEM(R5,$0xe1033e85)
	ITEM(R6,$0xe1033e86)
	ITEM(R7,$0xe1033e87)
	ITEM(R8,$0xe1033e88)
	ITEM(R9,$0xe1033e89)
	ITEM(R11,$0xe1033e8b)
	ITEM(R12,$0xe1033e8c)
	SUB.S $8, R2
	BGE big
tail:
	ADD.S $8, R2
	BEQ done
#ifdef FM_SHORT_TAIL
#include "tail_arm.h"
part7:
	ITEM(R4,$0xe1033e84)
part6:
	ITEM(R5,$0xe1033e85)
part5:
	ITEM(R6,$0xe1033e86)
part4:
	ITEM(R7,$0xe1033e87)
part3:
	ITEM(R8,$0xe1033e88)
part2:
	ITEM(R9,$0xe1033e89)
part1:
	ITEM(R11,$0xe1033e8b)
#else
small:
	MOVW.P 4(R1), R4
	ITEM(R4,$0xe1033e84)
	SUB.S $1, R2
	BNE small
#endif
done:
	MOVW R3, ret+12(FP)
	RET
