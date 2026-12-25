// Each function has the same prologue and epilogue. Both loops have
// identical branch distances. No loads, stores or calls inside a loop.
    PCALIGN $64
    MOVD dst+0(FP), R0
    MOVD src+8(FP), R1
    MOVD n+16(FP), R2
    MOVD R2, R3
    VLD1.P 16(R1), [V24.B16]
    VLD1.P 16(R1), [V16.B16]
    MOVW (R1), R13
    MOVW 4(R1), R14
    MOVW ZR, R4
    MOVW ZR, R5
    MOVW ZR, R6
    MOVW ZR, R7
    MOVW ZR, R8
    MOVW ZR, R9
    MOVW ZR, R10
    MOVW ZR, R11
    VEOR V0.B16, V0.B16, V0.B16
    VEOR V1.B16, V1.B16, V1.B16
    VEOR V2.B16, V2.B16, V2.B16
    VEOR V3.B16, V3.B16, V3.B16
    VEOR V4.B16, V4.B16, V4.B16
    VEOR V5.B16, V5.B16, V5.B16
    VEOR V6.B16, V6.B16, V6.B16
    VEOR V7.B16, V7.B16, V7.B16
    VEOR V8.B16, V8.B16, V8.B16
    VEOR V9.B16, V9.B16, V9.B16
    VEOR V10.B16, V10.B16, V10.B16
    VEOR V11.B16, V11.B16, V11.B16
    VEOR V12.B16, V12.B16, V12.B16
    VEOR V13.B16, V13.B16, V13.B16
    VEOR V14.B16, V14.B16, V14.B16
    VEOR V15.B16, V15.B16, V15.B16
    PCALIGN $64
loop1:
    FIRST
    SUBS $1, R2, R2
    BNE loop1
#undef FIRST
#ifdef SECOND
    PCALIGN $64
loop2:
    SECOND
    SUBS $1, R3, R3
    BNE loop2
#undef SECOND
#endif
    MOVW.P R4, 4(R0)
    MOVW.P R5, 4(R0)
    MOVW.P R6, 4(R0)
    MOVW.P R7, 4(R0)
    MOVW.P R8, 4(R0)
    MOVW.P R9, 4(R0)
    MOVW.P R10, 4(R0)
    MOVW.P R11, 4(R0)
    VST1.P [V0.B16, V1.B16, V2.B16, V3.B16], 64(R0)
    VST1.P [V4.B16, V5.B16, V6.B16, V7.B16], 64(R0)
    VST1.P [V8.B16, V9.B16, V10.B16, V11.B16], 64(R0)
    VST1.P [V12.B16, V13.B16, V14.B16, V15.B16], 64(R0)
    RET
