//go:build !armprobe && !purego

#include "textflag.h"

// m is divisible by four and n>=4. Load all four outer entries before
// opening four destination streams. The innermost 32-byte read supplies
// four consecutive rows of each stream, including the final aliased one.
TEXT ·insideCrossARM64(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD left+8(FP),R1
    MOVD right+16(FP),R2
    MOVD m+24(FP),R3
    MOVD n+32(FP),R4
    LSL $4,R4,R5
    LSR $2,R4,R11
    AND $3,R4,R12
inrows:
    VLD4R.P 32(R1),[V0.D2,V1.D2,V2.D2,V3.D2]
    ADD R5,R0,R6
    ADD R5,R6,R7
    ADD R5,R7,R8
    MOVD R2,R9
    MOVD R11,R13
infour:
    VLD1.P 32(R9),[V4.H8,V5.H8]
    WORD $0x0e640008 // SADDL V8.4S, V0.4H, V4.4H
    WORD $0x4e640009 // SADDL2 V9.4S, V0.8H, V4.8H
    WORD $0x0e65000a // SADDL V10.4S, V0.4H, V5.4H
    WORD $0x4e65000b // SADDL2 V11.4S, V0.8H, V5.8H
    VST1.P [V8.S4,V9.S4,V10.S4,V11.S4],64(R0)
    WORD $0x0e64002c // SADDL V12.4S, V1.4H, V4.4H
    WORD $0x4e64002d // SADDL2 V13.4S, V1.8H, V4.8H
    WORD $0x0e65002e // SADDL V14.4S, V1.4H, V5.4H
    WORD $0x4e65002f // SADDL2 V15.4S, V1.8H, V5.8H
    VST1.P [V12.S4,V13.S4,V14.S4,V15.S4],64(R6)
    WORD $0x0e640050 // SADDL V16.4S, V2.4H, V4.4H
    WORD $0x4e640051 // SADDL2 V17.4S, V2.8H, V4.8H
    WORD $0x0e650052 // SADDL V18.4S, V2.4H, V5.4H
    WORD $0x4e650053 // SADDL2 V19.4S, V2.8H, V5.8H
    VST1.P [V16.S4,V17.S4,V18.S4,V19.S4],64(R7)
    WORD $0x0e640074 // SADDL V20.4S, V3.4H, V4.4H
    WORD $0x4e640075 // SADDL2 V21.4S, V3.8H, V4.8H
    WORD $0x0e650076 // SADDL V22.4S, V3.4H, V5.4H
    WORD $0x4e650077 // SADDL2 V23.4S, V3.8H, V5.8H
    VST1.P [V20.S4,V21.S4,V22.S4,V23.S4],64(R8)
    SUBS $1,R13
    BNE infour
    CBZ R12,innext
    MOVD R12,R13
inone:
    FMOVD.P 8(R9),F4
    WORD $0x0e640008 // SADDL V8.4S, V0.4H, V4.4H
    FMOVQ.P F8,16(R0)
    WORD $0x0e64002c // SADDL V12.4S, V1.4H, V4.4H
    FMOVQ.P F12,16(R6)
    WORD $0x0e640050 // SADDL V16.4S, V2.4H, V4.4H
    FMOVQ.P F16,16(R7)
    WORD $0x0e640074 // SADDL V20.4S, V3.4H, V4.4H
    FMOVQ.P F20,16(R8)
    SUBS $1,R13
    BNE inone
innext:
    MOVD R8,R0
    SUBS $4,R3
    BNE inrows
    RET

// axisLine writes all positives first. Once a negative ID appears,
// the rest of that line is negative. Subtract widened values directly
// so a coefficient of -128 does not have to be negated in a byte.
TEXT ·insideLinesARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD base+24(FP),R3
    MOVD n+32(FP),R4
    MOVD R2,R5
iline:
    VMOV R3,V0.D2
    MOVBU.P 1(R2),R6
    CBZ R6,isave
iplus:
    MOVBU.P 1(R2),R7
    TBNZ $7,R7,ineg
    ADD R7<<2,R1,R8
    VLD1R (R8),[V1.S4]
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE iplus
    B isave
inext:
    MOVBU.P 1(R2),R7
ineg:
    AND $127,R7,R8
    ADD R8<<2,R1,R8
    VLD1R (R8),[V1.S4]
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE inext
isave:
    FMOVD.P F0,8(R0)
    SUBS $1,R4
    BNE iline
    SUB R5,R2,R2
    MOVD R2,ret+40(FP)
    RET

TEXT ·insidePatchARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
ipatch:
    MOVBU 2(R2),R5
    MOVHU.P 3(R2),R4
    ADD R4<<4,R0,R4
    VLD1 (R4),[V0.S4]
    TBNZ $7,R5,iminus
    ADD R5<<2,R1,R6
    VLD1R (R6),[V1.S4]
    VSXTL V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE ipatch
    RET
iminus:
    AND $127,R5,R6
    ADD R6<<2,R1,R6
    VLD1R (R6),[V1.S4]
    VSXTL V1.B8,V2.H8
    WORD $0x0e623000 // SSUBW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE ipatch
    RET
