//go:build arm.6 && armprobe && arborprobe && !purego

#include "textflag.h"
#include "shelf_macros_arm.h"

// A flipped input column contributes B[j] to the bias and -B[j] to
// the variable part. SIGN extends to 16 bits before negating -128.
#define SIGN(mask) \
    MOVW.P 4(R2),R5; SHELFHALF; TST $mask,R4; \
    WORD $0x16188f15; WORD $0x16199f17; WORD $0x161c5f75; WORD $0x161c7f77; \
    MOVM.IA.W [R5,R7],(R0)

TEXT ·arborCenterARM(SB),NOSPLIT,$0-16
    MOVW w+0(FP),R0
    MOVW bias+4(FP),R1
    MOVW b+8(FP),R2
    MOVW flip+12(FP),R3
    MOVW $0,R8
    MOVW $0,R9
    MOVW $0,R12
    MOVW $16,R11
group:
    MOVBU.P 1(R3),R4
    SIGN(1)
    SIGN(2)
    SIGN(4)
    SIGN(8)
    SIGN(16)
    SIGN(32)
    SIGN(64)
    SIGN(128)
    SUB.S $1,R11
    BNE group
    MOVM.IA [R8,R9],(R1)
    RET

// Indices are different and smaller than this entry. Ascending IDs
// give X+Y, descending IDs give Y-X. Keep all four lanes independent.
TEXT ·arborPairsARM(SB),NOSPLIT,$0-16
    MOVW w+0(FP),R0
    MOVW out+4(FP),R1
    MOVW pairs+8(FP),R2
    MOVW n+12(FP),R3
pair:
    MOVBU.P 1(R2),R4
    MOVBU.P 1(R2),R5
    MOVW R4<<3,R4
    MOVW R5<<3,R5
    WORD $0xe18060d4
    WORD $0xe18080d5
    CMP R5,R4
    WORD $0xb6188f16
    WORD $0xb6199f17
    WORD $0xc6188f76
    WORD $0xc6199f77
    MOVM.IA.W [R8,R9],(R1)
    SUB.S $1,R3
    BNE pair
    RET

#define OUTPUT \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0)
#define GET MOVBU.P 1(R1),R5; MOVW R5<<3,R5; WORD $0xe18260d5
#define PLUS GET; WORD $0xe6188f16; WORD $0xe6199f17
#define MINUS GET; WORD $0xe6188f76; WORD $0xe6199f77

// Same two-wide additive scan as the uncentered case, with an initial
// bias loaded from the final table entry on every row.
TEXT ·arborBiasARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW w+8(FP),R2
    MOVW bias+12(FP),R3
    MOVW m+16(FP),R12
biasRow:
    MOVBU.P 1(R1),R4
    MOVM.IA (R3),[R8,R9]
    SUB.S $2,R4
    BLT biasTail
biasPair:
    PLUS
    PLUS
    SUB.S $2,R4
    BGE biasPair
biasTail:
    TST $1,R4
    BEQ biasDone
    PLUS
biasDone:
    OUTPUT
    SUB.S $1,R12
    BNE biasRow
    RET

// The two bodies match altSplitARM. Resolve a count pair using a byte
// index or the inline four-plus-three bit layout. There is no per-term
// sign test. A 257th pair uses altSplitARM directly.
#define SCAN(add,tail,start,sub,last,done,row) \
    MOVW $0,R8; MOVW $0,R9; SUB.S $2,R4; BLT tail; \
add: PLUS; PLUS; SUB.S $2,R4; BGE add; \
tail: TST $1,R4; BEQ start; PLUS; \
start: SUB.S $2,R3; BLT last; \
sub: MINUS; MINUS; SUB.S $2,R3; BGE sub; \
last: TST $1,R3; BEQ done; MINUS; \
done: OUTPUT; SUB.S $1,R12; BNE row; RET

TEXT ·arborSizesARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW w+8(FP),R2
    MOVW book+12(FP),R11
    MOVW m+16(FP),R12
    CMP $0,R11
    BEQ narrow
bookRow:
    MOVBU.P 1(R1),R5
    ADD R5<<1,R11,R5
    MOVBU (R5),R4
    MOVBU 1(R5),R3
    SCAN(bp,bt,bs,bm,bl,bd,bookRow)
narrow:
    MOVBU.P 1(R1),R4
    TST $128,R4
    BNE wide
    MOVW R4>>4,R3
    AND $15,R4
    B counts
wide:
    BIC $128,R4
    MOVBU.P 1(R1),R3
    CMP $255,R3
    MOVW.EQ $128,R4
    MOVW.EQ $0,R3
counts:
    SCAN(np,nt,ns,nm,nl,nd,narrow)
