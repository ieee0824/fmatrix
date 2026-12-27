//go:build arm.6 && armprobe && livecutprobe && !purego

#include "textflag.h"

// ARM1176, aligned B only. SXTB16 twice, PKHBT, PKHTB give R6:R7
// in (0,1),(2,3) order. SADD16/SSUB16 then work lane by lane.
#define LCOLUMN \
    MOVBU.P 1(R2),R5; MOVW R5<<2(R1),R5; \
    WORD $0xe68f6075; WORD $0xe68f7475; \
    WORD $0xe6865817; WORD $0xe6877856; MOVW R5,R6
#define LDEST MOVBU.P 1(R2),R4; ADD R4<<3,R0,R4
#define LADD WORD $0xe6188f16; WORD $0xe6199f17
#define LSUB WORD $0xe6188f76; WORD $0xe6199f77
#define LZERO MOVW $0,R8; MOVW $0,R9
#define LSTORE MOVM.IA [R8,R9],(R4); SUB.S $1,R14

TEXT ·liveBuildARM(SB),NOSPLIT,$4-12
    MOVW w+0(FP),R0
    MOVW b+4(FP),R1
    MOVW code+8(FP),R3
    ADD $11,R3,R2
    LZERO
    MOVM.IA [R8,R9],(R0)
    ADD $1024,R0,R4
    MOVM.IA [R8,R9],(R4)
    MOVBU 1(R3),R14
    CMP $0,R14
    BEQ negatives
positive:
    LDEST
    LCOLUMN
    MOVM.IA [R6,R7],(R4)
    SUB.S $1,R14
    BNE positive
negatives:
    MOVBU 2(R3),R14
    CMP $0,R14
    BEQ pluses
negative:
    LDEST
    LCOLUMN
    LZERO
    LSUB
    LSTORE
    BNE negative
pluses:
    MOVBU 3(R3),R14
    CMP $0,R14
    BEQ minuses
plus:
    LDEST
    LCOLUMN
    MOVM.IA (R4),[R8,R9]
    LADD
    LSTORE
    BNE plus
minuses:
    MOVBU 4(R3),R14
    CMP $0,R14
    BEQ links
minus:
    LDEST
    LCOLUMN
    MOVM.IA (R4),[R8,R9]
    LSUB
    LSTORE
    BNE minus
links:
    MOVBU 5(R3),R14
    CMP $0,R14
    BEQ mirrors
link:
    LDEST
    MOVBU.P 1(R2),R5
    ADD R5<<3,R0,R5
    MOVM.IA (R5),[R6,R7]
    MOVM.IA (R4),[R8,R9]
    LADD
    LSTORE
    BNE link
mirrors:
    MOVBU 6(R3),R14
    CMP $0,R14
    BEQ bases
mirror:
    MOVBU.P 1(R2),R5
    EOR $128,R5,R4
    ADD R5<<3,R0,R5
    ADD R4<<3,R0,R4
    MOVM.IA (R5),[R6,R7]
    LZERO
    LSUB
    LSTORE
    BNE mirror
bases:
    LZERO
    MOVBU 7(R3),R14
    CMP $0,R14
    BEQ base1
sum0:
    LCOLUMN
    LADD
    SUB.S $1,R14
    BNE sum0
base1:
    ADD $2048,R0,R4
    MOVM.IA.W [R8,R9],(R4)
    LZERO
    MOVBU 8(R3),R14
    CMP $0,R14
    BEQ finish
sum1:
    LCOLUMN
    LADD
    SUB.S $1,R14
    BNE sum1
finish:
    MOVM.IA [R8,R9],(R4)
    RET

// R3,R4 hold the same initial sum for every row. LDRD R6,R7 and
// packed halfword addition. R10 belongs to the Go runtime.
#define LCGET MOVBU.P 1(R1),R5; MOVW R5<<3,R5; WORD $0xe18260d5; LADD
#define LCSTART MOVW R3,R8; MOVW R4,R9
#define LCOUT \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14
TEXT ·liveRowsARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R14
    MOVW width+16(FP),R11
    ADD $2048,R2,R12
    MOVM.IA (R12),[R3,R4]
    CMP $0,R11
    BEQ variable
    CMP $3,R11
    BEQ three
two:
    LCSTART
    LCGET
    LCGET
    LCOUT
    BNE two
    RET
three:
    LCSTART
    LCGET
    LCGET
    LCGET
    LCOUT
    BNE three
    RET
variable:
    MOVBU.P 1(R1),R11
    AND.S $127,R11,R11
    LCSTART
    BEQ save
terms:
    LCGET
    SUB.S $1,R11
    BNE terms
save:
    LCOUT
    BNE variable
    RET
