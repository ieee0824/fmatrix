// On entry R11 is the count minus four. Every 16 bytes describe
// four positions and eight weights. The short tail has ordinary words.
#ifdef ZIP_EIGHT
	SUBS $4, R11, R11
	BLT zip4test
zip8:
#ifdef ZIP_WORDS
#ifdef ZIP_OCTETS
    // First 16 bytes: all eight pairs of coefficients. The two loads
    // for indices overlap by 4 bytes for 12-bit positions, and by 0
    // for 16-bit positions. All three loads stay inside this group.
    MOVD 16(R3), R21
#ifdef ZIP_12
    MOVD 20(R3), R22
    FMOVQ.P 28(R3), F16
    UBFX $0, R21, $12, R12
    UBFX $12, R21, $12, R13
    UBFX $24, R21, $12, R14
    UBFX $36, R21, $12, R15
    UBFX $16, R22, $12, R16
    UBFX $28, R22, $12, R17
    UBFX $40, R22, $12, R19
    UBFX $52, R22, $12, R20
#else
    MOVD 24(R3), R22
    FMOVQ.P 32(R3), F16
    UBFX $0, R21, $16, R12
    UBFX $16, R21, $16, R13
    UBFX $32, R21, $16, R14
    UBFX $48, R21, $16, R15
    UBFX $0, R22, $16, R16
    UBFX $16, R22, $16, R17
    UBFX $32, R22, $16, R19
    UBFX $48, R22, $16, R20
#endif
#else
	// Eight word indices travel through integer registers. One
	// vector unzip takes the low half of all eight words for SDOT.
	LDPW (R3), (R12, R13)
	LDPW 8(R3), (R14, R15)
	LDPW 16(R3), (R16, R17)
	LDPW 24(R3), (R19, R20)
	VLD1.P 32(R3), [V18.B16, V19.B16]
	LSR $20, R12, R12
	LSR $20, R13, R13
	LSR $20, R14, R14
	LSR $20, R15, R15
	LSR $20, R16, R16
	LSR $20, R17, R17
	LSR $20, R19, R19
	LSR $20, R20, R20
	VUZP1 V19.H8, V18.H8, V16.H8
#endif
#else
	MOVHU 8(R3), R12
	MOVHU 10(R3), R13
	MOVHU 12(R3), R14
	MOVHU 14(R3), R15
	FMOVD 16(R3), F17
	MOVHU 24(R3), R16
	MOVHU 26(R3), R17
	MOVHU 28(R3), R19
	MOVHU 30(R3), R20
	FMOVD.P 32(R3), F16
#endif
	FMOVD (R8)(R12<<3), F24
	FMOVD (R8)(R13<<3), F25
	FMOVD (R8)(R14<<3), F26
	FMOVD (R8)(R15<<3), F27
	FMOVD (R8)(R16<<3), F4
	FMOVD (R8)(R17<<3), F5
	FMOVD (R8)(R19<<3), F6
	FMOVD (R8)(R20<<3), F7
	VZIP1 V25.H8, V24.H8, V24.H8
	VZIP1 V27.H8, V26.H8, V25.H8
	VZIP1 V5.H8, V4.H8, V26.H8
	VZIP1 V7.H8, V6.H8, V27.H8
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
#ifdef ZIP_WORDS
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
#else
	WORD $0x4f91e342 // SDOT V2.4S, V26.16B, V17.4B[0]
	WORD $0x4fb1e363 // SDOT V3.4S, V27.16B, V17.4B[1]
#endif
	SUBS $8, R11, R11
	BGE zip8
zip4test:
	ADDS $4, R11, R11
	BLT rest
#endif
loop4:
#ifdef ZIP_WORDS
	// No change at all to the original 32-bit records.
	LDPW (R3), (R12, R13)
	LDPW 8(R3), (R14, R15)
	VLD1.P 16(R3), [V17.B16]
	LSR $20, R12, R12
	LSR $20, R13, R13
	LSR $20, R14, R14
	LSR $20, R15, R15
	VUZP1 V17.H8, V17.H8, V16.H8
#else
	MOVHU 8(R3), R12
	MOVHU 10(R3), R13
	MOVHU 12(R3), R14
	MOVHU 14(R3), R15
	FMOVD.P 16(R3), F16
#endif
	FMOVD (R8)(R12<<3), F24
	FMOVD (R8)(R13<<3), F25
	FMOVD (R8)(R14<<3), F26
	FMOVD (R8)(R15<<3), F27
	VZIP1 V25.H8, V24.H8, V24.H8
	VZIP1 V27.H8, V26.H8, V25.H8
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	SUBS $4, R11, R11
#ifndef ZIP_EIGHT
	BGE loop4
#endif
