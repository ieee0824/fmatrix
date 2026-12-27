//go:build !purego && (!armprobe || translateprobe)

#include "textflag.h"

// Four bytes per right row. SADDW/SSUBW accumulate into an int16
// vector with |sum| <= 128 * 128, then widen *before* adding a parent.
// R2 code, R3 end, R4 destination. R5 flags, R6 parent, R7 length,
// R9 signed byte stride, V2 and V3 offsets for even and odd rows.
TEXT ·translateARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD code+16(FP),R2
    MOVD n+24(FP),R3
    ADD R2,R3
    MOVD R0,R4
shread:
    MOVBU.P 1(R2),R8
    CMP $144,R8
    BHS shrun
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R8,shlitend
shlit:
    MOVBU.P 1(R2),R10
    FMOVS (R1)(R10<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    SUBS $1,R8
    BNE shlit
    VSXTL V0.H4,V0.S4
shlitend:
    FMOVQ.P F0,16(R4)
shend:
    CMP R3,R2
    BLO shread
    RET

shrun:
    SUB $144,R8,R5
    MOVHU.P 2(R2),R6
    ADD R6<<4,R0,R6
    MOVHU.P 2(R2),R7
    MOVD $16,R9
    TBZ $1,R5,shdir
    NEG R9,R9
shdir:
    MOVD R5,R11
    MOVD $0,R12
shresidue:
    VEOR V0.B16,V0.B16,V0.B16
    MOVBU.P 1(R2),R8
    CBZ R8,shseed
shterms:
    MOVBU.P 1(R2),R10
    AND $127,R10,R13
    FMOVS (R1)(R13<<2),F1
    TBNZ $7,R10,shminus
    WORD $0x0e211000
    B shtermend
shminus:
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
shtermend:
    SUBS $1,R8
    BNE shterms
    VSXTL V0.H4,V0.S4
shseed:
    FMOVQ (R6),F1
    ADD R9,R6
    TBNZ $3,R11,shraw
    FMOVQ.P F0,16(R4)
    TBNZ $0,R5,shneg
    VSUB V1.S4,V0.S4,V0.S4
    B shready
shneg:
    VADD V1.S4,V0.S4,V0.S4
    B shready
shraw:
    // A negative source always uses a first-row anchor.
    VADD V1.S4,V0.S4,V1.S4
    FMOVQ.P F1,16(R4)
shready:
    SUB $1,R7
    CBNZ R12,shsecond
    VMOV V0.B16,V2.B16
    TBZ $2,R5,shsecond
    MOVD $1,R12
    LSR $1,R11,R11
    B shresidue
shsecond:
    VMOV V0.B16,V3.B16
    LSR $2,R7,R12
    AND $3,R7
    CBZ R12,shtail
    TBNZ $1,R5,shback
    TBNZ $0,R5,shsub
shadd:
    VLD1.P 64(R6),[V4.S4,V5.S4,V6.S4,V7.S4]
    VADD V4.S4,V2.S4,V4.S4
    VADD V5.S4,V3.S4,V5.S4
    VADD V6.S4,V2.S4,V6.S4
    VADD V7.S4,V3.S4,V7.S4
    VST1.P [V4.S4,V5.S4,V6.S4,V7.S4],64(R4)
    SUBS $1,R12
    BNE shadd
    B shtail
shsub:
    VLD1.P 64(R6),[V4.S4,V5.S4,V6.S4,V7.S4]
    VSUB V4.S4,V2.S4,V4.S4
    VSUB V5.S4,V3.S4,V5.S4
    VSUB V6.S4,V2.S4,V6.S4
    VSUB V7.S4,V3.S4,V7.S4
    VST1.P [V4.S4,V5.S4,V6.S4,V7.S4],64(R4)
    SUBS $1,R12
    BNE shsub
    B shtail
shback:
    TBNZ $0,R5,shbacksub
shbackadd:
    SUB $48,R6,R8
    VLD1 (R8),[V4.S4,V5.S4,V6.S4,V7.S4]
    SUB $64,R6
    VADD V7.S4,V2.S4,V16.S4
    VADD V6.S4,V3.S4,V17.S4
    VADD V5.S4,V2.S4,V18.S4
    VADD V4.S4,V3.S4,V19.S4
    VST1.P [V16.S4,V17.S4,V18.S4,V19.S4],64(R4)
    SUBS $1,R12
    BNE shbackadd
    B shtail
shbacksub:
    SUB $48,R6,R8
    VLD1 (R8),[V4.S4,V5.S4,V6.S4,V7.S4]
    SUB $64,R6
    VSUB V7.S4,V2.S4,V16.S4
    VSUB V6.S4,V3.S4,V17.S4
    VSUB V5.S4,V2.S4,V18.S4
    VSUB V4.S4,V3.S4,V19.S4
    VST1.P [V16.S4,V17.S4,V18.S4,V19.S4],64(R4)
    SUBS $1,R12
    BNE shbacksub
shtail:
    CBZ R7,shend
shone:
    FMOVQ (R6),F1
    ADD R9,R6
    TBNZ $0,R5,shonesub
    VADD V1.S4,V2.S4,V1.S4
    B shstore
shonesub:
    VSUB V1.S4,V2.S4,V1.S4
shstore:
    FMOVQ.P F1,16(R4)
    VMOV V2.B16,V0.B16
    VMOV V3.B16,V2.B16
    VMOV V0.B16,V3.B16
    SUBS $1,R7
    BNE shone
    B shend
