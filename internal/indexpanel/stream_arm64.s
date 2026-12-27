//go:build !purego && !armprobe

#include "textflag.h"

// Load only the four low bytes. SADDW/SSUBW keep the low four
// halfwords independent of any unused lanes.
TEXT ·streamLoadARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD base+24(FP),R3
    MOVD n+32(FP),R4
    MOVD R2,R5
llline:
    VMOV R3,V0.D2
    MOVBU.P 1(R2),R6
    CBZ R6,llsave
llplus:
    MOVBU.P 1(R2),R7
    TBNZ $7,R7,llminus
    FMOVS (R1)(R7<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE llplus
    B llsave
llnext:
    MOVBU.P 1(R2),R7
llminus:
    AND $127,R7,R7
    FMOVS (R1)(R7<<2),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE llnext
llsave:
    FMOVD.P F0,8(R0)
    SUBS $1,R4
    BNE llline
    SUB R5,R2,R2
    MOVD R2,ret+40(FP)
    RET

// The negative stream addresses R1 + 512 + 4*(id-128). Only form
// the actual in-bounds memory operand. R9 itself is never dereferenced.
TEXT ·streamSignedARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD base+24(FP),R3
    MOVD n+32(FP),R4
    MOVD R2,R5
    ADD $512,R1,R9
lsline:
    VMOV R3,V0.D2
    MOVBU.P 1(R2),R6
    CBZ R6,lssave
lsplus:
    MOVB.P 1(R2),R7
    TBNZ $7,R7,lsminus
    FMOVS (R1)(R7<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE lsplus
    B lssave
lsnext:
    MOVB.P 1(R2),R7
lsminus:
    FMOVS (R9)(R7<<2),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    SUBS $1,R6
    BNE lsnext
lssave:
    FMOVD.P F0,8(R0)
    SUBS $1,R4
    BNE lsline
    SUB R5,R2,R2
    MOVD R2,ret+40(FP)
    RET

// One byte for all eight groups. The last ID of each nonempty
// group has bit 7 set. V0,V4,V2,V6 hold the four independent sums.
TEXT ·streamMaskARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD base+24(FP),R3
    MOVD n+32(FP),R4
    MOVD R2,R5
    VMOV R3,V16.D2
bmloop:
    MOVBU.P 1(R2),R6
    CBZ R6,bmempty
    VMOV V16.B16,V0.B16
    VMOV V16.B16,V2.B16
    VMOV V16.B16,V4.B16
    VMOV V16.B16,V6.B16
    TBZ $0,R6,bmg0end
bmg0:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bmg0
bmg0end:
    TBZ $1,R6,bmg1end
bmg1:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bmg1
bmg1end:
    TBZ $2,R6,bmg2end
bmg2:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211084 // SADDW V4.8H,V4.8H,V1.8B
    TBZ $7,R7,bmg2
bmg2end:
    TBZ $3,R6,bmg3end
bmg3:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213084 // SSUBW V4.8H,V4.8H,V1.8B
    TBZ $7,R7,bmg3
bmg3end:
    TBZ $4,R6,bmg4end
bmg4:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211042 // SADDW V2.8H,V2.8H,V1.8B
    TBZ $7,R7,bmg4
bmg4end:
    TBZ $5,R6,bmg5end
bmg5:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213042 // SSUBW V2.8H,V2.8H,V1.8B
    TBZ $7,R7,bmg5
bmg5end:
    TBZ $6,R6,bmg6end
bmg6:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e2110c6 // SADDW V6.8H,V6.8H,V1.8B
    TBZ $7,R7,bmg6
bmg6end:
    TBZ $7,R6,bmg7end
bmg7:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e2130c6 // SSUBW V6.8H,V6.8H,V1.8B
    TBZ $7,R7,bmg7
bmg7end:
    FSTPD (F2,F6),16(R0)
    FSTPD.P (F0,F4),32(R0)
bmnext:
    SUBS $1,R4
    BNE bmloop
    SUB R5,R2,R2
    MOVD R2,ret+40(FP)
    RET
bmempty:
    FMOVQ F16,16(R0)
    FMOVQ.P F16,32(R0)
    B bmnext

// Low mask for individual rows. High mask for common and ascending
// groups in that order. Ascending groups read exactly 4 adjacent RHS rows.
TEXT ·streamAtomsARM64(SB),NOSPLIT,$0-48
    MOVD w+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD base+24(FP),R3
    MOVD n+32(FP),R4
    MOVD R2,R5
    VMOV R3,V16.D2
baloop:
    MOVHU.P 2(R2),R6
    CBZ R6,baempty
    VMOV V16.B16,V0.B16
    TBZ $8,R6,bag8end
bag8:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bag8
bag8end:
    TBZ $9,R6,bag9end
bag9:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bag9
bag9end:
    VMOV V0.D[0],V0.D[1]
    VMOV V0.B16,V2.B16
    TBZ $10,R6,bag10end
bag10:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    ADD R8<<2,R1,R8
    FMOVQ (R8),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    WORD $0x4e211042 // SADDW2 V2.8H,V2.8H,V1.16B
    TBZ $7,R7,bag10
bag10end:
    TBZ $11,R6,bag11end
bag11:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    ADD R8<<2,R1,R8
    FMOVQ (R8),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    WORD $0x4e213042 // SSUBW2 V2.8H,V2.8H,V1.16B
    TBZ $7,R7,bag11
bag11end:
    VEXT $8,V0.B16,V0.B16,V4.B16
    VEXT $8,V2.B16,V2.B16,V6.B16
    TBZ $0,R6,bag0end
bag0:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211000 // SADDW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bag0
bag0end:
    TBZ $1,R6,bag1end
bag1:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213000 // SSUBW V0.8H,V0.8H,V1.8B
    TBZ $7,R7,bag1
bag1end:
    TBZ $2,R6,bag2end
bag2:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211084 // SADDW V4.8H,V4.8H,V1.8B
    TBZ $7,R7,bag2
bag2end:
    TBZ $3,R6,bag3end
bag3:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213084 // SSUBW V4.8H,V4.8H,V1.8B
    TBZ $7,R7,bag3
bag3end:
    TBZ $4,R6,bag4end
bag4:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e211042 // SADDW V2.8H,V2.8H,V1.8B
    TBZ $7,R7,bag4
bag4end:
    TBZ $5,R6,bag5end
bag5:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e213042 // SSUBW V2.8H,V2.8H,V1.8B
    TBZ $7,R7,bag5
bag5end:
    TBZ $6,R6,bag6end
bag6:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e2110c6 // SADDW V6.8H,V6.8H,V1.8B
    TBZ $7,R7,bag6
bag6end:
    TBZ $7,R6,bag7end
bag7:
    MOVBU.P 1(R2),R7
    AND $127,R7,R8
    FMOVS (R1)(R8<<2),F1
    WORD $0x0e2130c6 // SSUBW V6.8H,V6.8H,V1.8B
    TBZ $7,R7,bag7
bag7end:
    FSTPD (F2,F6),16(R0)
    FSTPD.P (F0,F4),32(R0)
banext:
    SUBS $1,R4
    BNE baloop
    SUB R5,R2,R2
    MOVD R2,ret+40(FP)
    RET
baempty:
    FMOVQ F16,16(R0)
    FMOVQ.P F16,32(R0)
    B banext

// One signed column per three-byte correction.
TEXT ·streamPatchLoadARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
plloop:
    MOVBU 2(R2),R5
    MOVHU.P 3(R2),R4
    ADD R4<<4,R0,R4
    VLD1 (R4),[V0.S4]
    TBNZ $7,R5,plminus
    FMOVS (R1)(R5<<2),F1
    VSXTL V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE plloop
    RET
plminus:
    AND $127,R5,R5
    FMOVS (R1)(R5<<2),F1
    VSXTL V1.B8,V2.H8
    WORD $0x0e623000 // SSUBW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE plloop
    RET

// One signed column per three-byte correction.
TEXT ·streamPatchSignedARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
    ADD $512,R1,R9
psloop:
    MOVB 2(R2),R5
    MOVHU.P 3(R2),R4
    ADD R4<<4,R0,R4
    VLD1 (R4),[V0.S4]
    TBNZ $7,R5,psminus
    FMOVS (R1)(R5<<2),F1
    VSXTL V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE psloop
    RET
psminus:
    FMOVS (R9)(R5<<2),F1
    VSXTL V1.B8,V2.H8
    WORD $0x0e623000 // SSUBW V0.4S,V0.4S,V2.4H
    VST1 [V0.S4],(R4)
    SUBS $1,R3
    BNE psloop
    RET

// Each aligned four-byte coefficient is read at the byte offset 4*c.
// The signed product is widened separately on every iteration. In
// particular two * (-128) is representable without a byte negation.
DATA streamFactors<>+0(SB)/4,$0x01010101
DATA streamFactors<>+4(SB)/4,$0xffffffff
DATA streamFactors<>+8(SB)/4,$0x02020202
DATA streamFactors<>+12(SB)/4,$0xfefefefe
GLOBL streamFactors<>(SB),RODATA|NOPTR,$16

// A word either provides a delta, column and factor, or extends the
// delta without touching an output. A zero delta continues the row.
TEXT ·streamPatchWordsARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
    MOVD $streamFactors<>(SB),R9
pwread:
    MOVHU.P 2(R2),R4
    LSR $9,R4,R5
pwrow:
    CMP $127,R5
    BEQ pwskip
    ADD R5<<4,R0,R0
    FMOVQ (R0),F0
pwcell:
    AND $127,R4,R6
    UBFX $7,R4,$2,R7
    FMOVS (R1)(R6<<2),F1
    FMOVS (R9)(R7<<2),F3
    VSMULL V3.B8,V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    SUBS $1,R3
    BEQ pwlast
    MOVHU.P 2(R2),R4
    LSR $9,R4,R5
    CBZ R5,pwcell
    FMOVQ F0,(R0)
    B pwrow
pwlast:
    FMOVQ F0,(R0)
    RET
pwskip:
    AND $511,R4,R6
    ADD $1,R6
    ADD R6<<11,R0,R0
    SUB R6<<4,R0,R0
    SUB $1,R3
    B pwread

// Up to 64 columns: a single byte identifies both column and factor.
// Headers 0..31 select a single cell. Prefetch exactly two bytes, the
// guaranteed minimum at the start of any nonempty row.
TEXT ·streamPatchRowsARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
    ADD R2,R3,R3
    MOVD R0,R10
    MOVD $streamFactors<>(SB),R9
prrow:
    MOVHU (R2),R4
    TST $224,R4
    BNE prheader
    AND $31,R4,R5
    ADD R5<<4,R0,R0
    UBFX $8,R4,$6,R6
    LSR $14,R4,R7
    FMOVQ (R0),F0
    FMOVS (R1)(R6<<2),F1
    FMOVS (R9)(R7<<2),F3
    ADD $2,R2
    VSMULL V3.B8,V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    FMOVQ.P F0,16(R0)
    CMP R3,R2
    BNE prrow
    RET
prheader:
    MOVBU.P 1(R2),R4
    CMP $192,R4
    BHS prlong
    AND $31,R4,R6
    LSR $5,R4,R5
prjump:
    ADD R6<<4,R0,R0
prstart:
    ADD $1,R5
    FMOVQ (R0),F0
prcell:
    MOVBU.P 1(R2),R4
    AND $63,R4,R6
    LSR $6,R4,R7
    FMOVS (R1)(R6<<2),F1
    FMOVS (R9)(R7<<2),F3
    VSMULL V3.B8,V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    SUBS $1,R5
    BNE prcell
    FMOVQ.P F0,16(R0)
    CMP R3,R2
    BNE prrow
    RET
prlong:
    CMP $255,R4
    BEQ prabs
    SUB $192,R4
    MOVBU.P 1(R2),R6
    ORR R4<<8,R6,R4
    AND $7,R4,R5
    LSR $3,R4,R6
    B prjump
prabs:
    MOVHU.P 2(R2),R6
    MOVBU.P 1(R2),R5
    ADD R6<<4,R10,R0
    B prstart

// Up to 128 columns: the ordering of two distinct 7-bit column
// numbers encodes their common magnitude. The row flag describes
// an odd cell at the end, or an unmatched final pair of sizes 1,2.
TEXT ·streamPatchWideARM64(SB),NOSPLIT,$0-32
    MOVD dst+0(FP),R0
    MOVD b+8(FP),R1
    MOVD data+16(FP),R2
    MOVD n+24(FP),R3
    ADD R2,R3,R3
    MOVD R0,R10
    MOVD $streamFactors<>(SB),R9
pxrow:
    MOVHU (R2),R4
    TST $224,R4
    BNE pxheader
    UBFX $1,R4,$4,R5
    ADD R5<<4,R0,R0
    UBFX $8,R4,$7,R6
    LSR $15,R4,R7
    BFI $1,R4,$1,R7
    FMOVQ (R0),F0
    FMOVS (R1)(R6<<2),F1
    FMOVS (R9)(R7<<2),F3
    ADD $2,R2
    VSMULL V3.B8,V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    FMOVQ.P F0,16(R0)
    CMP R3,R2
    BNE pxrow
    RET
pxheader:
    MOVBU.P 1(R2),R4
    CMP $192,R4
    BHS pxlong
    UBFX $1,R4,$4,R6
    LSR $5,R4,R5
pxjump:
    ADD R6<<4,R0,R0
pxstart:
    AND $1,R4,R8
    ADD $1,R5
    FMOVQ (R0),F0
pxpair:
    CMP $1,R5
    BEQ pxodd
    MOVHU.P 2(R2),R4
    AND $127,R4,R6
    UBFX $8,R4,$7,R7
    FMOVS (R1)(R6<<2),F1
    FMOVS (R1)(R7<<2),F4
    UBFX $7,R4,$1,R11
    LSR $15,R4,R12
    CMP $2,R5
    BNE pxsame
    CBNZ R8,pxmixed
pxsame:
    CMP R7,R6
    CSET HI,R13
    ORR R13<<1,R11,R11
    ORR R13<<1,R12,R12
    B pxmultiply
pxmixed:
    ORR $2,R12
pxmultiply:
    FMOVS (R9)(R11<<2),F3
    FMOVS (R9)(R12<<2),F6
    VSMULL V3.B8,V1.B8,V2.H8
    VSMULL V6.B8,V4.B8,V5.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
    WORD $0x0e651000 // SADDW V0.4S,V0.4S,V5.4H
    SUBS $2,R5
    BNE pxpair
    B pxsave
pxodd:
    MOVBU.P 1(R2),R4
    AND $127,R4,R6
    LSR $7,R4,R7
    ORR R8<<1,R7,R7
    FMOVS (R1)(R6<<2),F1
    FMOVS (R9)(R7<<2),F3
    VSMULL V3.B8,V1.B8,V2.H8
    WORD $0x0e621000 // SADDW V0.4S,V0.4S,V2.4H
pxsave:
    FMOVQ.P F0,16(R0)
    CMP R3,R2
    BNE pxrow
    RET
pxlong:
    CMP $255,R4
    BEQ pxabs
    SUB $192,R4
    MOVBU.P 1(R2),R6
    ORR R4<<8,R6,R4
    UBFX $1,R4,$3,R5
    LSR $4,R4,R6
    B pxjump
pxabs:
    MOVHU.P 2(R2),R6
    MOVBU.P 1(R2),R4
    LSR $1,R4,R5
    ADD R6<<4,R10,R0
    B pxstart
