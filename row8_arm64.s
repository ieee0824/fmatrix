//go:build !purego

#include "textflag.h"

// Four independent rows hide the scale-to-FMLA latency. All indices
// address a 256-byte section of the 4 KiB table, relative to R19.
// R20 points to a 128-byte immutable scale table.
TEXT ·row8Tile(SB), NOSPLIT, $0-56
 MOVD c+0(FP), R0
 MOVD table+8(FP), R1
 MOVD refs+16(FP), R2
 MOVD blocks+24(FP), R3
 MOVD stride+32(FP), R4
 MOVD groups+40(FP), R5
 MOVD scales+48(FP), R20
rows:
 MOVD R1, R19
 ADD R4, R0, R6
 ADD R4, R6, R7
 ADD R4, R7, R8
 VLD1 (R0), [V0.S4,V1.S4]
 VLD1 (R6), [V2.S4,V3.S4]
 VLD1 (R7), [V4.S4,V5.S4]
 VLD1 (R8), [V6.S4,V7.S4]
 ADD R5, R2, R9
 ADD R5, R9, R10
 ADD R5, R10, R11
 MOVD R5, R12
group:
 MOVBU.P 1(R2), R13
 MOVBU.P 1(R9), R14
 MOVBU.P 1(R10), R15
 MOVBU.P 1(R11), R16
 AND $7, R13, R17
 ADD R17<<5, R19, R17
 VLD1 (R17), [V8.S4,V9.S4]
 AND $7, R14, R17
 ADD R17<<5, R19, R17
 VLD1 (R17), [V10.S4,V11.S4]
 AND $7, R15, R17
 ADD R17<<5, R19, R17
 VLD1 (R17), [V12.S4,V13.S4]
 AND $7, R16, R17
 ADD R17<<5, R19, R17
 VLD1 (R17), [V14.S4,V15.S4]
 ADD $256, R19
 LSR $3, R13
 LSR $3, R14
 LSR $3, R15
 LSR $3, R16
 MOVWU (R20)(R13<<2), R13
 MOVWU (R20)(R14<<2), R14
 MOVWU (R20)(R15<<2), R15
 MOVWU (R20)(R16<<2), R16
 VDUP R13, V16.S4
 VDUP R14, V17.S4
 VDUP R15, V18.S4
 VDUP R16, V19.S4
 VFMLA V16.S4, V8.S4, V0.S4
 VFMLA V16.S4, V9.S4, V1.S4
 VFMLA V17.S4, V10.S4, V2.S4
 VFMLA V17.S4, V11.S4, V3.S4
 VFMLA V18.S4, V12.S4, V4.S4
 VFMLA V18.S4, V13.S4, V5.S4
 VFMLA V19.S4, V14.S4, V6.S4
 VFMLA V19.S4, V15.S4, V7.S4
 SUBS $1, R12
 BNE group
 VST1 [V0.S4,V1.S4], (R0)
 VST1 [V2.S4,V3.S4], (R6)
 VST1 [V4.S4,V5.S4], (R7)
 VST1 [V6.S4,V7.S4], (R8)
 ADD R4, R8, R0
 MOVD R11, R2
 SUBS $1, R3
 BNE rows
 RET
