// R2 = 16*remaining logical records + quartets left in this frame.
// One quartet decrements both counters at once by 4*16 + 1.
// Leaders are genuine records. Unused tags never cause a read ahead.
    MOVW R2<<4,R2
leader:
    MOVW.P 4(R1),R14
    SUB $16,R2
    MOVW R14>>16,R12
    AND.S $15,R12
    ORR R12,R2
    MOVW R14>>20,R12
    ADD R12<<4,R0,R12
    MOVM.IA (R12),[R7-R9,R11]
    WEIGHT4
    ACC4
    // Neither data movement nor SMLAD changes the Z flag.
    BEQ advance
    MOVW R12,R0
#ifdef FRAME_DOUBLE
    TST $1,R2
    BEQ two
    QUARTET
    SUB $65,R2
    TST $15,R2
    BEQ resume
two:
    QUARTET
    QUARTET
    SUB $130,R2
    TST $15,R2
    BNE two
resume:
#else
quartets:
    QUARTET
    SUB $65,R2
    TST $15,R2
    BNE quartets
#endif
    MOVW base-28(SP),R0
advance:
    CMP $0,R2
    BNE leader
