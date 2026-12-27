//go:build !armprobe && !purego

#include "textflag.h"

// Four signed bytes extend to four halfwords. The second half of the
// vector is ignored. The encoder lists the positive literals first.
TEXT ·radixLinesARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP), R0
    MOVD b+8(FP), R1
    MOVD data+16(FP), R2
    MOVD base+24(FP), R3
    MOVD n+32(FP), R4
    MOVD R2, R5
rline:
    VMOV R3, V0.D2
    MOVBU.P 1(R2), R6
    CBZ R6, rsave
rvalue:
    MOVBU.P 1(R2), R7
    AND $127, R7, R8
    ADD R8<<2, R1, R8
    VLD1R (R8), [V1.S4]
    VSXTL V1.B8, V2.H8
    TBNZ $7, R7, rsub
    VADD V2.H8, V0.H8, V0.H8
    B rnext
rsub:
    VSUB V2.H8, V0.H8, V0.H8
rnext:
    SUBS $1, R6
    BNE rvalue
rsave:
    FMOVD.P F0, 8(R0)
    SUBS $1, R4
    BNE rline
    SUB R5, R2, R2
    MOVD R2, ret+40(FP)
    RET

TEXT ·radixPatchARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP), R0
    MOVD b+8(FP), R1
    MOVD data+16(FP), R2
    MOVD n+24(FP), R3
rpatch:
    MOVHU (R2), R4
    MOVBU 2(R2), R5
    ADD $3, R2
    ADD R4<<4, R0, R4
    AND $127, R5, R6
    ADD R6<<2, R1, R6
    VLD1 (R4), [V0.S4]
    VLD1R (R6), [V1.S4]
    VSXTL V1.B8, V2.H8
    VSXTL V2.H4, V3.S4
    TBNZ $7, R5, rpminus
    VADD V3.S4, V0.S4, V0.S4
    B rpstore
rpminus:
    VSUB V3.S4, V0.S4, V0.S4
rpstore:
    VST1 [V0.S4], (R4)
    SUBS $1, R3
    BNE rpatch
    RET
