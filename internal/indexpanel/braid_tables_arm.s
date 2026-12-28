//go:build arm.6 && armprobe && braidprobe && !purego

#include "textflag.h"

// Take the four byte positions separately, advancing by four RHS rows
// per stage. Keep (0,2) and (1,3) in lanes. A backward doubling stage
// enumerates masks in descending order with no postprocessing pass.
#define INITIAL MOVW R0,R4; MOVW $0,R8; MOVW $0,R9; MOVW $1,R11; MOVW R2,R14
#define NEXT MOVW.P 16(R1),R5; WORD $0xe68f7475; WORD $0xe68f5075; MOVW R11,R6; MOVW R4,R12
#define ACC WORD $0xe6188f15; WORD $0xe6199f17
#define ADVANCE(fill,stage) \
    SUB.S $1,R6; BNE fill; MOVW R11<<1,R11; SUB.S $1,R14; BNE stage; SUB R2<<4,R1; ADD $4,R1

TEXT ·braidBuildARM(SB),NOSPLIT,$4-16
    MOVW tmp+0(FP),R0
    MOVW b+4(FP),R1
    MOVW width+8(FP),R2
    MOVW blocks+12(FP),R3
    MOVW R3<<1,R3
tablePair:
    INITIAL
    MOVM.IA.W [R8,R9],(R0)
forwardStage:
    NEXT
forwardFill:
    MOVM.IA.W (R12),[R8,R9]
    ACC
    MOVM.IA.W [R8,R9],(R0)
    ADVANCE(forwardFill,forwardStage)
    ADD R11<<3,R0
    INITIAL
    MOVM.DB.W [R8,R9],(R0)
reverseStage:
    NEXT
reverseFill:
    MOVM.DB.W (R12),[R8,R9]
    ACC
    MOVM.DB.W [R8,R9],(R0)
    ADVANCE(reverseFill,reverseStage)
    MOVW R4,R0
    SUB.S $1,R3
    BEQ tablesDone
    TST $1,R3
    ADD.EQ R2<<4,R1
    SUB.EQ $16,R1
    B tablePair
tablesDone:
    RET

// R11 = 8*(2^(width+1)-1). On the second member of each pair,
// BIC reflects the digit and also supplies bit width (the second
// table's bias). Both offsets remain aligned and inside the pair.
#define LOAD MOVM.IA.W (R1),[R4,R5,R12,R14]
#define ZERO MOVW $0,R8; MOVW $0,R9
#define PLUS67 WORD $0xe6188f16; WORD $0xe6199f17
#define PLUS45 WORD $0xe6188f14; WORD $0xe6199f15
#define START ORR R4,R3; ORR R5,R3; ORR R5<<1,R4
#define JOIN ORR R12,R3; ORR R12<<2,R4,R12; ORR R14<<3,R12; ORR R14,R3
#define X5 ORR R5<<4,R12; ORR R5,R3
#define X6 ORR R6<<5,R12; ORR R6,R3
#define X7 ORR R7<<6,R12; ORR R7,R3
#define W4 START; JOIN
#define W5 START; MOVW.P 4(R1),R5; JOIN; X5
#define W6 START; MOVM.IA.W (R1),[R5,R6]; JOIN; X5; X6
#define W7 START; MOVM.IA.W (R1),[R5-R7]; JOIN; X5; X6; X7

// LDRD R6,[R2,R4] then LDRD R4,[R2,R14]. Add independent work
// before consuming R6/R7. The final LDRD feeds the next stage.
#define PAIRS(stride) \
    AND R12<<3,R11,R4; BIC R12>>5,R11,R14; WORD $0xe18260d4; WORD $0xe18240de; \
    ADD $stride,R2; AND R12>>13,R11,R14; BIC R12>>21,R11,R12; PLUS67; \
    WORD $0xe18260de; PLUS45; PLUS67; WORD $0xe18260dc
#define FIRST(width,stride) LOAD; ZERO; width; PAIRS(stride)
#define MORE(old,width,stride) LOAD; ADD $old,R2; PLUS67; width; PAIRS(stride)
#define DONE(remaining,label) \
    SUB $remaining,R2; MOVW end-4(SP),R12; PLUS67; \
    WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
    MOVM.IA.W [R4-R7],(R0); CMP R12,R0; BNE label; MOVW R3,ret+20(FP); RET

// Flat control takes identical inputs and identical table offsets,
// but consumes each LDRD immediately. Keep the row-end work identical.
#define FLATBODY \
    AND R12<<3,R11,R4; WORD $0xe18260d4; PLUS67; \
    BIC R12>>5,R11,R14; WORD $0xe18260de; PLUS67; ADD $256,R2; \
    AND R12>>13,R11,R14; WORD $0xe18260de; PLUS67; \
    BIC R12>>21,R11,R12; WORD $0xe18260dc
#define FLATNEXT PLUS67; ADD $256,R2; LOAD; W4; FLATBODY

TEXT ·braidScanARM(SB),NOSPLIT,$4-24
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW tmp+8(FP),R2
    MOVW m+12(FP),R4
    ADD R4<<4,R0,R4
    MOVW R4,end-4(SP)
    MOVW $0,R3
    MOVW mode+16(FP),R5
    MOVW $248,R11
    CMP $3,R5
    BEQ flat
    CMP $4,R5
    BEQ p4
    CMP $5,R5
    BEQ mask65
    CMP $6,R5
    BEQ p64
    CMP $7,R5
    BEQ mask67
    B p74
flat:
    LOAD; ZERO; W4; FLATBODY
    FLATNEXT
    FLATNEXT
    FLATNEXT
    FLATNEXT
    FLATNEXT
    FLATNEXT
    FLATNEXT
    DONE(3840,flat)
p4:
    FIRST(W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    MORE(256,W4,256)
    DONE(3840,p4)
mask65:
    MOVW $504,R11
p65:
    FIRST(W5,512)
    MORE(512,W5,512)
    MORE(512,W5,512)
    MORE(512,W5,512)
    ORR $512,R11
    MORE(512,W6,1024)
    MORE(1024,W6,1024)
    BIC $512,R11
    DONE(7168,p65)
p64:
    FIRST(W4,256)
    MORE(256,W4,256)
    ORR $768,R11
    MORE(256,W6,1024)
    MORE(1024,W6,1024)
    MORE(1024,W6,1024)
    MORE(1024,W6,1024)
    BIC $768,R11
    DONE(8192,p64)
mask67:
    MOVW $1016,R11
p67:
    FIRST(W6,1024)
    MORE(1024,W6,1024)
    MORE(1024,W6,1024)
    ORR $1024,R11
    MORE(1024,W7,2048)
    MORE(2048,W7,2048)
    BIC $1024,R11
    DONE(12288,p67)
p74:
    FIRST(W4,256)
    ORR $1792,R11
    MORE(256,W7,2048)
    MORE(2048,W7,2048)
    MORE(2048,W7,2048)
    MORE(2048,W7,2048)
    BIC $1792,R11
    DONE(14848,p74)
