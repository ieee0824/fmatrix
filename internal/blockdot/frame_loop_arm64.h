// Every leader is one ordinary weight pair with four bits of length.
// R8 is the start of this table segment. R21 holds the table row of
// the current leader and R22 counts its subsequent 12-byte frames.
leader:
    MOVWU.P 4(R3), R13
    LSR $20, R13, R14
    ADD R14<<3, R8, R21
    UBFX $16, R13, $4, R22
    FMOVD (R21), F24
    AND $65535, R13, R13
    FMOVD R13, F16
    VZIP1 V24.H8, V24.H8, V24.H8
    WORD $0x4f90e303 // SDOT into V3
    SUB $1, R11, R11
    CBZ R22, advance
    SUB R22<<2, R11, R11
#ifdef FRAME_DOUBLE
    SUBS $2, R22, R22
    BLT one
two:
    // Both 12-byte groups are present. Load eight indices into integer
    // registers, the two sets of coefficients straight into the SIMD bank.
    MOVBU 1(R3), R13
    MOVBU 2(R3), R14
    MOVBU 3(R3), R15
    FMOVD 4(R3), F16
    MOVBU 12(R3), R16
    MOVBU 13(R3), R17
    MOVBU 14(R3), R19
    MOVBU 15(R3), R20
    FMOVD 16(R3), F17
    MOVBU.P 24(R3), R12
    FMOVD (R21)(R12<<3), F24
    FMOVD (R21)(R13<<3), F25
    FMOVD (R21)(R14<<3), F26
    FMOVD (R21)(R15<<3), F27
    FMOVD (R21)(R16<<3), F4
    FMOVD (R21)(R17<<3), F5
    FMOVD (R21)(R19<<3), F6
    FMOVD (R21)(R20<<3), F7
    VZIP1 V25.B16, V24.B16, V24.B16
    VZIP1 V27.B16, V26.B16, V25.B16
    VZIP1 V5.B16, V4.B16, V26.B16
    VZIP1 V7.B16, V6.B16, V27.B16
    WORD $0x4f90e300
    WORD $0x4fb0e321
    WORD $0x4f91e342
    WORD $0x4fb1e363
    SUBS $2, R22, R22
    BGE two
one:
    // Underflow by one means an odd group count; by two means even.
    ADDS $1, R22, R22
    BNE advance
#else
quartets:
#endif
    MOVBU 1(R3), R13
    MOVBU 2(R3), R14
    MOVBU 3(R3), R15
    FMOVD 4(R3), F16
    MOVBU.P 12(R3), R12
    FMOVD (R21)(R12<<3), F24
    FMOVD (R21)(R13<<3), F25
    FMOVD (R21)(R14<<3), F26
    FMOVD (R21)(R15<<3), F27
    VZIP1 V25.B16, V24.B16, V24.B16
    VZIP1 V27.B16, V26.B16, V25.B16
    WORD $0x4f90e300
    WORD $0x4fb0e321
#ifndef FRAME_DOUBLE
    SUBS $1, R22, R22
    BNE quartets
#endif
advance:
    CBNZ R11, leader
