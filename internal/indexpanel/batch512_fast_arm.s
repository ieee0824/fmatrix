//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

#include "textflag.h"

// 0 <= width <= 128. floor((w+2)/3) == ((w+2)*171)>>9.
// One read of both counts produces the histogram, packed lengths and
// aggregate byte bound. R3 is bin[0], each bucket occupies six bytes.
TEXT ·batch512FastMeasureARM(SB),NOSPLIT,$4-20
    MOVW s+0(FP),R0
    ADD $5248,R0,R1
    ADD $32,R1,R2
    ADD $1024,R2,R3
    ADD $1024,R0
    MOVW first+4(FP),R4
    ADD R4,R2
    MOVW rows+8(FP),R4
    MOVW $0,R5
    MOVW $0,R6
    MOVW $171,R7
measure:
    MOVW.P 4(R0),R8
    MOVBU.P 1(R1),R9
    SUB.S $1,R4
    ADD R9,R8
    ADD $2,R8,R9
    ADD R8<<1,R8,R11
    MUL R7,R9,R12
    ADD R11<<1,R3,R11
    MOVHU (R11),R14
    MOVW R12>>9,R12
    ADD R8,R5
    ADD $1,R14
    ADD R12,R6
    MOVW R12<<2,R9
    MOVB R9,256(R2)
    MOVB.P R8,1(R2)
    MOVH R14,(R11)
    BNE measure
    MOVW R6<<2,R6
    MOVW R6,size+12(FP)
    MOVW R5,terms+16(FP)
    RET

// Walk each row from the largest ID to the smallest. High selectors
// grow in memory in descending order and old selectors in ascending
// order. R5 contains the three +1 biases. Shift by eight for +256.
// R6 tracks all remaining labels and R7 tracks the leading high part.
TEXT ·batch512FastWordsARM(SB),NOSPLIT,$4-20
    MOVW s+0(FP),R0
    ADD $5248,R0,R1
    ADD $1152,R0,R2
    ADD $1024,R0
    MOVW dst+4(FP),R3
    MOVW size+8(FP),R4
    ADD R4,R3
    MOVW first+12(FP),R4
    MOVW $0x40201,R5
row:
    MOVW.P 4(R0),R6
    MOVBU.P 1(R1),R7
    ADD R6,R2,R8
    ADD $128,R2
    ADD.S R7,R6
    BEQ next
    SUB R7,R2,R9
    CMP $3,R6
    BLO tiny
    CMP $0,R7
    BEQ old
    CMP $3,R7
    BLO mixed
high:
    MOVBU.P 1(R9),R11
    MOVBU.P 1(R9),R12
    MOVBU.P 1(R9),R14
    SUB $3,R7
    SUB $3,R6
    ORR R11<<18,R14
    ORR R12<<9,R14
    ADD R5<<8,R14
    CMP $3,R7
    MOVW.W R14,-4(R3)
    BHS high
    CMP $0,R7
    BEQ checkold
mixed:
    // Exactly one or two high labels remain. The word may also
    // contain one or two old labels, or just padding at the left.
    MOVBU.P 1(R9),R11
    ADD $256,R11
    MOVW R11<<18,R14
    CMP $1,R6
    BEQ put
    CMP $2,R7
    MOVBU.EQ (R9),R12
    MOVBU.NE.W -1(R8),R12
    ADD.EQ $256,R12
    ADD.NE $1,R12
    ORR R12<<9,R14
    CMP $2,R6
    BEQ put
    MOVBU.W -1(R8),R12
    SUB $3,R6
    ADD $1,R12
    ORR R12,R14
    MOVW.W R14,-4(R3)
checkold:
    CMP $3,R6
    BLO partial
old:
    MOVBU.W -1(R8),R11
    MOVBU.W -1(R8),R12
    MOVBU.W -1(R8),R14
    SUB $3,R6
    ORR R11<<18,R14
    ORR R12<<9,R14
    ADD R5,R14
    CMP $3,R6
    MOVW.W R14,-4(R3)
    BHS old
partial:
    CMP $0,R6
    BEQ next
    MOVBU.W -1(R8),R11
    CMP $2,R6
    MOVBU.EQ -1(R8),R12
    ADD $1,R11
    ADD.EQ $1,R12
    MOVW R11<<18,R14
    ORR.EQ R12<<9,R14
put:
    MOVW.W R14,-4(R3)
next:
    MOVW end+16(FP),R11
    ADD $1,R4
    CMP R11,R4
    BNE row
    RET
tiny:
    // Widths one and two place the output row in the top byte.
    CMP $0,R7
    MOVBU.NE.P 1(R9),R11
    MOVBU.EQ.W -1(R8),R11
    ADD.NE $256,R11
    ADD.EQ $1,R11
    MOVW R11<<9,R14
    ORR R4<<24,R14
    CMP $1,R6
    BEQ put
    CMP $2,R7
    MOVBU.EQ (R9),R12
    MOVBU.NE -1(R8),R12
    ADD.EQ $256,R12
    ADD.NE $1,R12
    ORR R12,R14
    B put

// Advance both bucket cursors in original row order. Source rows
// descend, target rows ascend. Within a row copy aligned words
// backwards. There is no source load for an empty row.
TEXT ·batch512FastPlaceARM(SB),NOSPLIT,$4-24
    MOVW s+0(FP),R0
    ADD $5248,R0
    ADD $32,R0
    ADD $1024,R0,R1
    ADD $768,R1,R2
    ADD $6,R2
    MOVW dst+4(FP),R3
    MOVW src+8(FP),R4
    MOVW size+12(FP),R5
    ADD R5,R4
    MOVW first+16(FP),R5
    MOVW end+20(FP),R6
    ADD R5,R0
place:
    MOVBU 256(R0),R8
    MOVBU.P 1(R0),R7
    ADD R7<<1,R7,R9
    ADD R9<<1,R1,R9
    MOVHU 2(R9),R11
    SUB $1,R7,R12
    CMP $2,R12
    BLO copyrow
    MOVHU 4(R9),R12
    CMP $0,R8
    SUB $1,R12
    ADD R12,R2,R14
    MOVH R12,4(R9)
    MOVB R5,(R14)
    BEQ following
copyrow:
    ADD R8,R11
    MOVH R11,2(R9)
    ADD R3,R11
    CMP $16,R8
    BLO words
bulk:
    MOVM.DB.W (R4),[R7,R9,R12,R14]
    SUB $16,R8
    CMP $16,R8
    MOVM.DB.W [R7,R9,R12,R14],(R11)
    BHS bulk
    CMP $0,R8
    BEQ following
words:
    MOVW.W -4(R4),R7
    SUB.S $4,R8
    MOVW.W R7,-4(R11)
    BNE words
following:
    ADD $1,R5
    CMP R6,R5
    BNE place
    RET
