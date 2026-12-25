#ifdef COUNTDOWN
    SUBS $128, R11, R11
    BLT rawSuffix
#ifdef WALK_ANCHORS
    MOVD R8, R22
#endif
#else
// R23 counts the leading octets, R11 the remaining records.
    LSR $16, R11, R23
    AND $65535, R11, R11
    CBZ R23, suffix
#endif
leading:
#ifdef TIGHT_PREFIX
#ifdef PAIRED_PREFIX
    MOVWU 20(R3), R20
    FMOVQ 4(R3), F16
    MOVWU.P 24(R3), R21
    LSR $20, R21, R12
#ifdef WALK_ANCHORS
    ADD R12<<3, R22, R22
#else
    ADD R12<<3, R8, R22
#endif
    UBFX $14, R21, $6, R13
    UBFX $0, R21, $7, R14
    UBFX $7, R21, $7, R15
    UBFX $0, R20, $8, R16
    UBFX $8, R20, $8, R17
    UBFX $16, R20, $8, R19
    LSR $24, R20, R20
#else
    MOVD 16(R3), R21
    FMOVQ.P 24(R3), F16
    UBFX $0, R21, $12, R12
    ADD R12<<3, R8, R22
    UBFX $26, R21, $6, R13
    UBFX $19, R21, $7, R14
    UBFX $12, R21, $7, R15
    UBFX $32, R21, $8, R16
    UBFX $40, R21, $8, R17
    UBFX $48, R21, $8, R19
    UBFX $56, R21, $8, R20
#endif
	FMOVD (R22), F24
	FMOVD (R22)(R13<<3), F25
	FMOVD (R22)(R14<<3), F26
	FMOVD (R22)(R15<<3), F27
	FMOVD (R22)(R16<<3), F4
	FMOVD (R22)(R17<<3), F5
	FMOVD (R22)(R19<<3), F6
	FMOVD (R22)(R20<<3), F7
#else
    MOVD 16(R3), R21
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
	FMOVD (R8)(R12<<3), F24
	FMOVD (R8)(R13<<3), F25
	FMOVD (R8)(R14<<3), F26
	FMOVD (R8)(R15<<3), F27
	FMOVD (R8)(R16<<3), F4
	FMOVD (R8)(R17<<3), F5
	FMOVD (R8)(R19<<3), F6
	FMOVD (R8)(R20<<3), F7
#endif
#ifdef PAIRED_PREFIX
	VZIP1 V25.B16, V24.B16, V24.B16
	VZIP1 V27.B16, V26.B16, V25.B16
	VZIP1 V5.B16, V4.B16, V26.B16
	VZIP1 V7.B16, V6.B16, V27.B16
#else
	VZIP1 V25.H8, V24.H8, V24.H8
	VZIP1 V27.H8, V26.H8, V25.H8
	VZIP1 V5.H8, V4.H8, V26.H8
	VZIP1 V7.H8, V6.H8, V27.H8
#endif
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
#ifdef COUNTDOWN
    SUBS $128, R11, R11
    BGT leading
    BEQ seen
rawSuffix:
    NEG R11, R11
#else
    SUBS $1, R23, R23
    BNE leading
suffix:
    CBZ R11, seen
#endif
