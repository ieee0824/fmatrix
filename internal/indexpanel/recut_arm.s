//go:build arm.6 && armprobe && recutprobe && !purego

#include "textflag.h"

// LDRD R6,R7,[R2,R5] and halfword addition into R8,R9.
// R10 belongs to Go. R14 is saved in the prologue.
#define RCADD \
    WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17
#define RCGET \
    MOVBU.P 1(R1),R5; MOVW R5<<3,R5; RCADD
#define RCEXT \
    WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define RCOUT RCEXT; MOVM.IA.W [R6-R9],(R0); SUB.S $1,R14

TEXT ·recutRulesARM(SB),NOSPLIT,$4-12
    MOVW w+0(FP),R2
    MOVW program+4(FP),R1
    MOVW n+8(FP),R14
rcloop:
    MOVBU.P 3(R1),R3
    MOVBU -2(R1),R5
    MOVW R5<<3,R5
    WORD $0xe18280d5
    MOVBU -1(R1),R5
    MOVW R5<<3,R5
    RCADD
    ADD R3<<3,R2,R3
    MOVM.IA [R8,R9],(R3)
    SUB.S $1,R14
    BNE rcloop
    RET

// At fixed width use the order of the first and last byte to select K.
// In variable width the high bit of the length selects K.
#define RCFIRST \
    CMP R11,R5; MOVW R12,R11; ADD.CC $8,R11; \
    MOVM.IA (R11),[R8,R9]; MOVW R5<<3,R5; RCADD
#define RCLENGTH \
    AND $128,R3,R11; ADD R11>>4,R12,R11; AND $127,R3,R3

TEXT ·recutRowsARM(SB),NOSPLIT,$12-20
    MOVW dst+0(FP),R0
    MOVW rows+4(FP),R1
    MOVW w+8(FP),R2
    MOVW n+12(FP),R14
    MOVW width+16(FP),R4
    ADD $2048,R2,R12
    CMP $0,R4
    BLT page
    BEQ variable
    CMP $3,R4
    BEQ three
two:
    MOVBU.P 1(R1),R5
    MOVBU (R1),R11
    RCFIRST
    RCGET
    RCOUT
    BNE two
    RET
three:
    MOVBU.P 1(R1),R5
    MOVBU 1(R1),R11
    RCFIRST
    RCGET
    RCGET
    RCOUT
    BNE three
    RET
variable:
    MOVBU.P 1(R1),R3
    RCLENGTH
    MOVM.IA (R11),[R8,R9]
    CMP $0,R3
    BEQ write
next:
    RCGET
    SUB.S $1,R3
    BNE next
write:
    RCOUT
    BNE variable
    RET

// R14 remaining rows, R4 left in the group, R3 terms, R11 K.
// Stack words save page capacity, destination and bucket length.
page:
    MOVW $256,R5
    MOVW R5,remaining-4(SP)
group:
    MOVBU.P 1(R1),R3
    MOVBU.P 1(R1),R4
    ADD $1,R4
    SUB R4,R14
    MOVW remaining-4(SP),R5
    SUB R4,R5
    MOVW R5,remaining-4(SP)
    RCLENGTH
member:
    MOVM.IA (R11),[R8,R9]
    MOVBU.P 1(R1),R5
    ADD R5<<4,R0,R5
    MOVW R5,address-8(SP)
    MOVW R4,count-12(SP)
    MOVW R3,R4
    CMP $0,R4
    BEQ scatter
terms:
    RCGET
    SUB.S $1,R4
    BNE terms
scatter:
    RCEXT
    MOVW address-8(SP),R5
    MOVM.IA [R6-R9],(R5)
    MOVW count-12(SP),R4
    SUB.S $1,R4
    BNE member
    CMP $0,R14
    BEQ done
    MOVW remaining-4(SP),R5
    CMP $0,R5
    BNE group
    ADD $4096,R0
    B page
done:
    RET
