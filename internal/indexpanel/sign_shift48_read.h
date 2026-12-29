    MOVW R1,next-16(SP)
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R3
    ADD R3<<3,R5,R0
    ADD R3<<4,R5,R5
    MOVW R5,end-20(SP)
    AND $3,R3,R4
    MOVW w+12(FP),R2
    ADD $504,R2
    ADD $GAP,R2,R5
    ADD $GAP,R5,R12
    ADD $GAP,R12,R14
    MOVW $504,R11
    MOVW phase-12(SP),R3
    MOVW a+4(FP),R1
    ADD R3<<2,R1
    CMP $0,R3
    BNE middle
opening:
    CMP $1,R4
    BEQ opening1
    CMP $2,R4
    BEQ opening2
    CMP $3,R4
    BEQ opening3
opening4:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening3:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening2:
    WIDE(OPEN,EMPTY,EMPTY,HI0,EMPTY)
opening1:
    WIDE(OPEN,EMPTY,EMPTY,HI0,COUNTER)
    CMP R3,R0
    BNE opening4
    MOVW next-16(SP),R1
    MOVW $1,R3
    B wide
middle:
    CMP $1,R4
    BEQ middle1
    CMP $2,R4
    BEQ middle2
    CMP $3,R4
    BEQ middle3
middle4:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle3:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle2:
    WIDE(LDA,CONT,PLUS,HI1,EMPTY)
middle1:
    WIDE(LDA,CONT,PLUS,HI1,COUNTER)
    CMP R3,R0
    BNE middle4
    MOVW next-16(SP),R1
    MOVW w+12(FP),R0
    PAIR7
    PAIR6
    B6; FIX; G64; ADD $24,R1
    MOVW a+4(FP),R1
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R3
    ADD R3<<3,R5,R0
    ADD R3<<3,R1
    ADD R3<<2,R1
    AND $3,R3,R4
    MOVW w+12(FP),R2
    ADD $2544,R2,R14
    ADD $1016,R2
    MOVW $504,R11
    MOVW $1016,R12
last:
    CMP $1,R4
    BEQ last1
    CMP $2,R4
    BEQ last2
    CMP $3,R4
    BEQ last3
last4:
    FINAL
last3:
    FINAL
last2:
    FINAL
last1:
    FINAL
    CMP R0,R5
    BNE last4
    RET
