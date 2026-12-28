//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// R0 old counts, R1 high counts, R2 descriptors, R3 buckets, R4 row.
// R5 descends from the as-yet free end. Once cumulative IDs exceed
// the size, count every remaining row without storing even a partial ID.
TEXT ·halfFast512StageARM(SB),NOSPLIT,$4-28
    MOVW s+0(FP),R0
    ADD $1024,R0
    ADD $128,R0,R4
    ADD $4096,R4,R1
    ADD $32,R1,R2
    ADD $1024,R2,R3
    MOVW first+16(FP),R9
    ADD R9<<2,R2
    MOVW dst+4(FP),R5
    MOVW size+8(FP),R8
    MOVW terms+12(FP),R7
    MOVW rows+20(FP),R6
    ADD R8,R5
    SUB R7,R5
measure:
    MOVW.P 4(R0),R9
    MOVBU.P 1(R1),R11
    MOVW R7<<16,R12
    ORR R9<<8,R12
    ORR R11,R12
    MOVW.P R12,4(R2)
    ADD R9,R11,R12
    ADD R12,R7
    ADD R12<<1,R12,R14
    ADD R14<<1,R3,R14
    MOVHU (R14),R12
    CMP R8,R7
    ADD $1,R12
    MOVH R12,(R14)
    BHI advance
    CMP $0,R11
    BEQ original
    ADD $128,R4,R14
    SUB R11,R14
high:
    MOVBU.P 1(R14),R12
    SUB.S $1,R11
    MOVB.W R12,-1(R5)
    BNE high
original:
    CMP $0,R9
    BEQ advance
    ADD R9,R4,R14
old:
    MOVBU.W -1(R14),R12
    SUB.S $1,R9
    MOVB.W R12,-1(R5)
    BNE old
advance:
    ADD $128,R4
    SUB.S $1,R6
    BNE measure
    MOVW R7,total+24(FP)
    RET

// R0 sorted descriptors overlay the dead mask array, R1 descriptors
// in original order, R2 buckets (6 bytes each), R3 reversed headers.
TEXT ·halfFast512OrderARM(SB),NOSPLIT,$0-8
    MOVW s+0(FP),R0
    ADD $5248,R0,R1
    ADD $32,R1
    ADD $1024,R1,R2
    ADD $768,R2,R3
    ADD $6,R3
    MOVW n+4(FP),R4
    MOVW $0,R5
order:
    MOVW.P 4(R1),R6
    AND $255,R6,R7
    AND $0xff00,R6,R8
    ADD R8>>8,R7
    ADD R7<<1,R7,R8
    ADD R8<<1,R2,R8
    MOVHU 2(R8),R9
    MOVHU 4(R8),R11
    ADD R9<<2,R0,R12
    ADD $1,R9
    MOVW R6,(R12)
    SUB $1,R11
    MOVH R9,2(R8)
    MOVH R11,4(R8)
    ADD R11,R3,R12
    MOVB R5,(R12)
    ADD $1,R5
    CMP R4,R5
    BNE order
    RET

// Process the odd last byte first. LSRS leaves the low bit in C,
// and Z indicates no pairs remain. Read both bytes before any store.
#define H512RUN(base,loop,done) \
    MOVBU.CS.W -1(R5),R6; ADD.CS R6<<3,base,R6; MOVH.CS.W R6,-2(R0); BEQ done; \
loop: MOVBU.W -1(R5),R6; MOVBU.W -1(R5),R7; ADD R6<<3,base,R6; ADD R7<<3,base,R7; \
    MOVH.W R6,-2(R0); SUB.S $1,R11; MOVH.W R7,-2(R0); BNE loop

// R0 dst end, R1 source end, R2 descriptor end, R3 rows left.
// Each row reads the added IDs, then the original IDs, backwards.
TEXT ·halfFast512WideARM(SB),NOSPLIT,$0-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW rows+8(FP),R2
    MOVW terms+12(FP),R4
    MOVW n+16(FP),R3
    ADD R4<<1,R0
    ADD R4,R1
    ADD R3<<2,R2
    MOVW $2048,R8
    MOVW $8,R9
row:
    MOVW.W -4(R2),R4
    SUB R4>>16,R1,R5
    AND $255,R4,R11
    MOVW.S R11>>1,R11
    H512RUN(R8,extra,original)
original:
    AND $0xff00,R4,R11
    MOVW.S R11>>9,R11
    H512RUN(R9,old,next)
next:
    SUB.S $1,R3
    BNE row
    RET
