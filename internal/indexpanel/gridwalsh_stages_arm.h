// Shared grid and affine ARM1176 butterflies. Leaves H(0) in R4,R5.
    MOVW data+0(FP),R11
    MOVW n+4(FP),R12
    ADD R12<<3,R11,R12
    MOVW $8,R2
gridStage:
    MOVW R11,R0
gridBlock:
    ADD R2,R0,R1
    MOVW R1,R3
gridPair:
    MOVM.IA (R0),[R4,R5]
    MOVM.IA (R1),[R6,R7]
    WORD $0xe6148f16 // SADD16 R8,R4,R6
    WORD $0xe6159f17 // SADD16 R9,R5,R7
    WORD $0xe6146f76 // SSUB16 R6,R4,R6
    WORD $0xe6157f77 // SSUB16 R7,R5,R7
    MOVM.IA.W [R8,R9],(R0)
    MOVM.IA.W [R6,R7],(R1)
    CMP R3,R0
    BNE gridPair
    MOVW R1,R0
    CMP R12,R0
    BNE gridBlock
    ADD R2,R2,R2
    ADD R2,R11,R3
    CMP R12,R3
    BNE gridStage
    MOVM.IA (R11),[R4,R5]
