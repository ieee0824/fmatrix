//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego

#include "textflag.h"

// One stage only. R0 remains the global output base. R1/R3 are the low
// and high cursors, R2 the right table, R14 the reusable long-row entry.
// R12 packs 256*(rows left-1) + groups left, including this group.
// The caller owns the middle of the buffer. Never use cursor equality
// as the termination test or load the next group after the final row.
#define LOAD MOVM.IA (R2),[R8,R9]
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define READ MOVW.P 4(R1),R4
#define POS MOVHU.W -2(R3),R5
#define SAVE ADD R5<<4,R0,R5; MOVM.IA [R6-R9],(R5)
#define NEXTGROUP \
    ADD.S $255,R12; BNE group; \
    MOVW src+4(FP),R4; MOVW size+12(FP),R5; \
    SUB R4,R1; ADD R4,R5; SUB R3,R5; \
    MOVW R1,lo+20(FP); MOVW R5,hi+24(FP); RET
#define SHORTEND(label) PROMOTE; SAVE; SUB.S $256,R12; BPL label; NEXTGROUP
#define ID0 AND R4<<3,R11,R5
#define ID1 AND R4>>5,R11,R5
#define ID2 AND R4>>13,R11,R5
#define ID3 AND R4>>21,R11,R5
#define FULL \
    ID0; GET; SUM; ID1; GET; SUM; ID2; GET; SUM; ID3; GET; READ; SUM
#define FOUR FULL; FULL; FULL; FULL
#define SIXTEEN FOUR; FOUR; FOUR; FOUR

TEXT ·emitFourARM(SB),NOSPLIT,$4-28
    // Read the ABI0 words in order: dst, src, table, size, groups.
    MOVW $dst+0(FP),R5
    MOVM.IA (R5),[R0-R3,R12]
    ADD R1,R3
    MOVW $255,R11
    MOVW R11<<3,R11
group:
    MOVBU.W -1(R3),R4
    MOVBU.W -1(R3),R5
    ORR R5<<8,R12
    CMP $125,R4
    BHS short
    // h = 128-t, 0..124. The preceding 31 words allow all four
    // lanes as entry points. Only the first lane of the last is legal.
    BIC $3,R4,R5
    ADD R4<<4,R5
    LOAD
    READ
    WORD $0xe08fe005 // ADD R14,PC,R5. Byte displacement 16*h+(h&~3).
    WORD $0xe1a0f00e // MOV PC,R14
    SIXTEEN; FOUR; FOUR; FOUR; FULL; FULL; FULL
    ID0; GET; ID1; SUM; GET; ID2; SUM; GET; ID3; SUM; GET; POS; SUM
    PROMOTE
    SAVE
    SUB.S $256,R12
    WORD $0x58920300 // LDMPL R2,{R8,R9}
    MOVW.PL.P 4(R1),R4
    WORD $0x51a0f00e // MOVPL PC,R14
    NEXTGROUP

short:
    CMP $128,R4
    BHS zero
    SUB $125,R4
    WORD $0xe08ff104 // ADD PC,PC,R4,LSL #2. Only 0,1,2 are legal.
    WORD $0
    B three
    B two
    B one

three:
    LOAD
    READ
    ID1; GET; ID2; SUM; GET; ID3; SUM; GET; POS; SUM
    SHORTEND(three)
two:
    // One word [x,y,posLo,posHi]. Extract position during the final GET.
    LOAD
    READ
    ID0; GET; ID1; SUM; GET; MOVW R4>>16,R5; SUM
    SHORTEND(two)
one:
    // [x,0,posLo,posHi]. The zero byte makes word>>12 equal to 16*pos.
    LOAD
    READ
    ID0; GET; ADD R4>>12,R0,R5; SUM
    PROMOTE
    MOVM.IA [R6-R9],(R5)
    SUB.S $256,R12
    BPL one
    NEXTGROUP
zero:
    BHI invalid
    LOAD
    PROMOTE
writezero:
    POS
    SAVE
    SUB.S $256,R12
    BPL writezero
    NEXTGROUP
invalid:
    MOVW $0,R4
    MOVW R4,lo+20(FP)
    MOVW R4,hi+24(FP)
    RET
