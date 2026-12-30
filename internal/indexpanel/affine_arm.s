//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && !purego

#include "textflag.h"

// Subtract the signed scatter columns and return their unsigned
// (original column) sum N. R10 is reserved by the Go ABI.
TEXT ·affineScatterARM(SB),NOSPLIT,$0-24
    MOVW w+0(FP),R0
    MOVW b+4(FP),R1
    MOVW z+8(FP),R2
    MOVW count+12(FP),R3
    MOVW $0,R11
    MOVW $0,R12
affineNext:
    MOVBU.P 1(R2),R4
    MOVBU.P 1(R2),R5
    ADD R4<<3,R0,R4
    MOVW R5<<2(R1),R5
    WORD $0xe68f8075 // SXTB16 R8,R5
    WORD $0xe68f9475 // SXTB16 R9,R5,ROR #8
    WORD $0xe6885819 // PKHBT R5,R8,R9,LSL #16
    WORD $0xe6899858 // PKHTB R9,R9,R8,ASR #16
    MOVM.IA (R4),[R6,R7]
    WORD $0xe61bbf15 // SADD16 R11,R11,R5
    WORD $0xe61ccf19 // SADD16 R12,R12,R9
    WORD $0xe6166f75 // SSUB16 R6,R6,R5
    WORD $0xe6177f79 // SSUB16 R7,R7,R9
    MOVM.IA [R6,R7],(R4)
    SUB.S $1,R3
    BNE affineNext
    MOVW R11,lo+16(FP)
    MOVW R12,hi+20(FP)
    RET

// H[0] + N is the sum of positive columns. Add N again to obtain
// S. All three sums are within 128*128, including -128 inputs.
// Signed halving operates on the untruncated 17-bit sum/difference.
TEXT ·affineWalshARM(SB),NOSPLIT,$0-20
#include "gridwalsh_stages_arm.h"
    MOVW lo+8(FP),R6
    MOVW hi+12(FP),R7
    MOVW plus+16(FP),R2
    WORD $0xe6144f16 // SADD16 R4,R4,R6
    WORD $0xe6155f17 // SADD16 R5,R5,R7
    WORD $0xe6144f16 // SADD16 R4,R4,R6
    WORD $0xe6155f17 // SADD16 R5,R5,R7
    CMP $0,R2
    BNE affinePlus
affineMinus:
    MOVM.IA (R11),[R6,R7]
    WORD $0xe6346f76 // SHSUB16 R6,R4,R6
    WORD $0xe6357f77 // SHSUB16 R7,R5,R7
    MOVM.IA.W [R6,R7],(R11)
    CMP R12,R11
    BNE affineMinus
    RET
affinePlus:
    MOVM.IA (R11),[R6,R7]
    WORD $0xe6346f16 // SHADD16 R6,R4,R6
    WORD $0xe6357f17 // SHADD16 R7,R5,R7
    MOVM.IA.W [R6,R7],(R11)
    CMP R12,R11
    BNE affinePlus
    RET
