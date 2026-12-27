//go:build !armprobe && !purego

#include "textflag.h"

// Both reads are before the write, even if an input is being recycled.
TEXT ·recutRulesARM64(SB),NOSPLIT,$0-24
    MOVD w+0(FP),R0
    MOVD program+8(FP),R1
    MOVD n+16(FP),R2
more:
    MOVBU 0(R1),R3
    MOVBU 1(R1),R4
    MOVBU 2(R1),R5
    ADD $3,R1
    FMOVD (R0)(R4<<3),F0
    FMOVD (R0)(R5<<3),F1
    VADD V1.H4,V0.H4,V0.H4
    FMOVD F0,(R0)(R3<<3)
    SUBS $1,R2
    BNE more
    RET

// The full row contribution, before adding K, is (x - (q XOR h))*B.
// Its signed value in each lane is within [-16384,16384] even if a
// temporary was reduced mod 65536. SADDL widens while adding K.
#define WIDEN WORD $0x0e620000
#define CHOOSE \
    CMP R6,R5; CSEL LO,R11,R10,R8; FMOVD R8,F2; \
    FMOVD (R2)(R5<<3),F0; FMOVD (R2)(R6<<3),F1; \
    VADD V1.H4,V0.H4,V0.H4
#define SAVE \
    WIDEN; FMOVQ.P F0,16(R0); SUBS $1,R3
#define GATHER \
    MOVBU.P 1(R1),R5; FMOVD (R2)(R5<<3),F1; VADD V1.H4,V0.H4,V0.H4
#define STOREPAGE \
    WIDEN; ADD R8<<4,R0,R9; FMOVQ F0,(R9); SUBS $1,R7

TEXT ·recutRowsARM64(SB),NOSPLIT,$0-40
    MOVD dst+0(FP),R0
    MOVD rows+8(FP),R1
    MOVD w+16(FP),R2
    MOVD n+24(FP),R3
    MOVD width+32(FP),R4
    MOVD 2048(R2),R10
    MOVD 2056(R2),R11
    CBZ R4,variable
    CMP $2,R4
    BLT page
    BGT three
two:
    MOVBU 0(R1),R5
    MOVBU 1(R1),R6
    ADD $2,R1
    CHOOSE
    SAVE
    BNE two
    RET
three:
    MOVBU 0(R1),R5
    MOVBU 1(R1),R7
    MOVBU 2(R1),R6
    ADD $3,R1
    CHOOSE
    FMOVD (R2)(R7<<3),F3
    VADD V3.H4,V0.H4,V0.H4
    SAVE
    BNE three
    RET
variable:
    MOVBU.P 1(R1),R5
    AND $127,R5,R4
    TST $128,R5
    CSEL NE,R11,R10,R8
    FMOVD R8,F2
    VEOR V0.B16,V0.B16,V0.B16
    CBZ R4,writevar
vloop:
    GATHER
    SUBS $1,R4
    BNE vloop
writevar:
    SAVE
    BNE variable
    RET

// Dispatch once per run of equal length and root bit. The byte before
// each row holds its original destination inside this 4 KiB page.
page:
    MOVD $256,R12
chunk:
    MOVBU 0(R1),R5
    MOVBU 1(R1),R7
    ADD $2,R1
    ADD $1,R7
    SUB R7,R12
    SUB R7,R3
    AND $127,R5,R4
    TST $128,R5
    CSEL NE,R11,R10,R8
    FMOVD R8,F2
    CMP $2,R4
    BEQ pair
    BLT small
    CMP $3,R4
    BEQ triple
longrow:
    MOVBU.P 1(R1),R8
    VEOR V0.B16,V0.B16,V0.B16
    MOVD R4,R6
longloop:
    GATHER
    SUBS $1,R6
    BNE longloop
    STOREPAGE
    BNE longrow
    B finish
small:
    CBZ R4,empty
single:
    MOVBU 0(R1),R8
    MOVBU 1(R1),R5
    ADD $2,R1
    FMOVD (R2)(R5<<3),F0
    STOREPAGE
    BNE single
    B finish
empty:
    VSXTL V2.H4,V0.S4
emptyrow:
    MOVBU.P 1(R1),R8
    ADD R8<<4,R0,R9
    FMOVQ F0,(R9)
    SUBS $1,R7
    BNE emptyrow
    B finish
pair:
    MOVBU 0(R1),R8
    MOVBU 1(R1),R5
    MOVBU 2(R1),R6
    ADD $3,R1
    FMOVD (R2)(R5<<3),F0
    FMOVD (R2)(R6<<3),F1
    VADD V1.H4,V0.H4,V0.H4
    STOREPAGE
    BNE pair
    B finish
triple:
    MOVBU 0(R1),R8
    MOVBU 1(R1),R5
    MOVBU 2(R1),R6
    MOVBU 3(R1),R13
    ADD $4,R1
    FMOVD (R2)(R5<<3),F0
    FMOVD (R2)(R6<<3),F1
    FMOVD (R2)(R13<<3),F3
    VADD V1.H4,V0.H4,V0.H4
    VADD V3.H4,V0.H4,V0.H4
    STOREPAGE
    BNE triple
finish:
    CBZ R3,done
    CBNZ R12,chunk
    ADD $4096,R0
    B page
done:
    RET
