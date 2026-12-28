// All three encodings differ only in coefficients loaded by MOVI.
    MOVD dst+0(FP),R0
    MOVD a+8(FP),R1
    MOVD groups+16(FP),R2
    MOVD k+24(FP),R3
#ifdef RADIX_28
    VMOVI $253,V20.B16
#else
    VMOVI $3,V20.B16
#endif
    VMOVI $9,V21.B16
#ifdef RADIX_28
    VMOVI $28,V22.B16
#else
    VMOVI $27,V22.B16
#endif
    VMOVI $FINAL_TRIT,V23.B16
    VMOVI $0,V25.B16
    VMOVI $0,V26.B16
    VMOVI $0,V27.B16
    VMOVI $0,V28.B16
strip:
    LSR $5,R3,R4
    ADD R3,R1,R5
    ADD R3<<1,R1,R6
    ADD R3<<2,R1,R8
    ADD R3<<3,R1,R12
    ADD R3,R6,R7
    ADD R3,R8,R9
    ADD R3<<1,R8,R10
    ADD R3,R12,R13
    ADD R3,R10,R11
depth:
    // Pair loads place even and odd rows next to each other, so ST2
    // interleaves octets without needing a separate permutation.
    FLDPQ.P 32(R1),(F16,F18)
    FLDPQ.P 32(R5),(F17,F19)
    FLDPQ.P 32(R6),(F0,F2)
    FLDPQ.P 32(R7),(F1,F3)
    FLDPQ.P 32(R8),(F4,F6)
    FLDPQ.P 32(R9),(F5,F7)
    CHECK(V16,V17,V18,V19)
    FLDPQ.P 32(R10),(F8,F10)
    FLDPQ.P 32(R11),(F9,F11)
    STEP(V20,V0,V1,V2,V3)
    FLDPQ.P 32(R12),(F12,F14)
    FLDPQ.P 32(R13),(F13,F15)
    STEP(V21,V4,V5,V6,V7)
    STEP(V22,V8,V9,V10,V11)
    STEP(V23,V12,V13,V14,V15)
    VST2.P [V16.D2,V17.D2],32(R0)
    VST2.P [V18.D2,V19.D2],32(R0)
    SUBS $1,R4
    BNE depth
    MOVD R13,R1
    SUBS $1,R2
    BNE strip
    VUMAX V26.B16,V25.B16,V25.B16
    VUMAX V28.B16,V27.B16,V27.B16
    VUMAX V27.B16,V25.B16,V25.B16
    VUMAXV V25.B16,V25
    VMOV V25.B[0],R4
    CMP $1,R4
    CSET LS,R4
    MOVB R4,ret+32(FP)
    RET
