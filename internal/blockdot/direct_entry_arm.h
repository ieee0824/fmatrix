// The first ADD selects either the 70-word prefix loop or one of
// eight 9-word suffix slots. On the prefix path R2 ends at -256*z.
// The second ADD has a 1-word bias so z=0 can mark an empty suffix.
// tools/armprobe/direct_entry.py verifies all targets in the final ELF.
    AND $255,R2,R12
    ADD R12<<2,R15,R15
    WORD $0xe1a00000
directPrefix:
    PAIRED8
    SUB.S $1048576,R2
    BGT directPrefix
    MOVW base-28(SP),R0
    BEQ seen
    RSB $0,R2,R2
    AND $0xff00,R2,R12
    ADD R12>>6,R15,R15
    WORD $0xe1a00000
    WORD $0xe1a00000
directEight:
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    SUB.S $65536,R2
    BGE directEight
