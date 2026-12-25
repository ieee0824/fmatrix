// SIMD unpacking for four independent words. Either read the same
// words on both paths (split), or send the vector back to the integer
// side (extract). The A and B layouts remain unchanged.
loop4:
#ifndef FROM_VECTOR
	LDPW (R3), (R12, R13)
	LDPW 8(R3), (R14, R15)
#endif
	VLD1.P 16(R3), [V17.B16]
#ifdef FROM_VECTOR
	VMOV V17.S[0], R12
	VMOV V17.S[1], R13
	VMOV V17.S[2], R14
	VMOV V17.S[3], R15
#endif
	VUSHR $16, V17.S4, V18.S4
	ADDR0
	ADDR1
	VAND V29.B16, V17.B16, V16.B16
	VAND V30.B16, V18.B16, V18.B16
	ADDR2
	ADDR3
	VUSHL V18.S4, V16.S4, V16.S4
	WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
	WORD $0x4fb0e321 // SDOT V1.4S, V25.16B, V16.4B[1]
	WORD $0x4f90eb42 // SDOT V2.4S, V26.16B, V16.4B[2]
	WORD $0x4fb0eb63 // SDOT V3.4S, V27.16B, V16.4B[3]
	SUBS $4, R11, R11
	BGE loop4
