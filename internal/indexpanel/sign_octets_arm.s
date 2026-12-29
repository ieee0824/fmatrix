//go:build arm.6 && !purego && (!armprobe || (bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "trit_signs_table.h"

// One reflected Gray path of 256 vertices. The second half reverses
// the highest change in each remaining subpath. No R10 (Go g).
#define H64 G32; HIGHMINUS(20); H32
#define H128 G64; HIGHMINUS(24); H64
#define G256 G128; HIGHPLUS(28); H128
#define OCTET LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); EXTRA(28); NEGATE; G256

// R0: compact partials. R1: stream of Gray ranks. R12: 255*8.
// R2: A. R5 (R14 while emitting): B. R11 toggles between C and D.
// R8:R9: four signed 16-bit sums. R6:R7: LDRD temporary.
// Alternate ABCD, ABDC, so each row moves R11 just once.
#define A0 WORD $0xe18280d4
#define A WORD $0xe18260d4
#define B5 WORD $0xe18560d4
#define B14 WORD $0xe18e60d4
#define UPPER WORD $0xe18b60d4
#define INDEXC AND R3>>13,R12,R4
#define INDEXD AND R3>>21,R12,R4
#define UP ADD $2048,R11
#define DOWN SUB $2048,R11
#define NOPART
#define DEC4 SUB.S $4,R14
#define HEAD MOVW.P 4(R1),R3
#define MID HEAD; MOVM.IA (R0),[R8,R9]
#define FINAL HEAD; MOVM.IA.W (R0),[R8,R9]
#define LOW MOVHU.P 4(R1),R3
#define LOWMID LOW; MOVM.IA (R0),[R8,R9]
#define LOWFINAL LOW; MOVM.IA.W (R0),[R8,R9]
#define TAKE4(read,first,add,second,i,j,move,after) \
 read; AND R3<<3,R12,R4; first; AND R3>>5,R12,R4; add; \
 second; i; PLUS; UPPER; move; j; PLUS; UPPER; after; PLUS
#define FORWARD(read,first,add,second) TAKE4(read,first,add,second,INDEXC,INDEXD,UP,NOPART)
#define REVERSE(read,first,add,second,after) TAKE4(read,first,add,second,INDEXD,INDEXC,DOWN,after)
#define TAKE2(read,first,add,second,after) \
 read; AND R3<<3,R12,R4; first; AND R3>>5,R12,R4; add; second; after; PLUS

// Last 32 signs only in OctetJoin. Shift B and D at shared slots,
// then compensate in E, exactly as in SignSeams.
#define SEVEN LOW3; EXTRA(12); EXTRA(16); EXTRA(20); EXTRA(24); NEGATE
#define SIX LOW3; EXTRA(12); EXTRA(16); EXTRA(20); NEGATE
#define CENTER(left,right) \
 SUB16(14,8,11); MOVW R14,left(SP); SUB16(14,9,12); MOVW R14,right(SP); \
 SUB $8,R0; MOVW R11,R8; MOVW R12,R9
#define FIX(left,right) \
 MOVW left(SP),R11; MOVW right(SP),R12; ADD16(8,8,11); ADD16(9,9,12)
#define JOIN(after) \
 FINAL; AND R3<<3,R12,R4; WORD $0xe10260d4; AND R3>>4,R12,R4; PLUS; \
 A; AND R3>>11,R11,R4; PLUS; WORD $0xe10e60d4; AND R3>>17,R11,R4; PLUS; \
 B14; BIC R3>>23,R12,R4; PLUS; B14; after; PLUS

TEXT ·signOctetsARM(SB),NOSPLIT,$44-24
    MOVW a+4(FP),R1
    MOVW R1,nextA-4(SP)
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R14
    ADD R14<<3,R5,R0
    MOVW mode+20(FP),R4
    CMP $0,R4
    BEQ external
    CMP $1,R4
    BEQ tail
    // At the front, leave the high half for 8*m partial bytes.
    ADD $7,R5,R11
    BIC $7,R11
    B placed
external:
    MOVW w+12(FP),R11
    ADD $4096,R11
    B placed
tail:
    // H = m - 512 - (dst mod 8)/4. Place partials at dst+8*H.
    // In the last pass both cursors meet after exactly H rows.
    SUB $4096,R0
    TST $4,R5
    SUB.NE $8,R0
    ADD R14<<3,R0,R11
    ADD.NE $4,R11
placed:
    MOVW R0,partial-8(SP)
    MOVW R11,upper-12(SP)
    MOVW b+8(FP),R1
    MOVW $0,R3
stage:
    // h counts 16-column pairs. Scan four octets or only two.
    MOVW R3,h-16(SP)
    MOVW mode+20(FP),R4
    CMP $4,R4
    BEQ two
    CMP $6,R3
    BLO four
    CMP $3,R4
    BEQ seam
    CMP $2,R4
    BEQ two
four:
    ADD $128,R1,R6
    B prepare
two:
    ADD $64,R1,R6
prepare:
    MOVW R6,stop-20(SP)
    ADD $64,R1,R6
    MOVW R6,swap-24(SP)
    MOVW w+12(FP),R0
build:
    OCTET
    ADD $32,R1
    MOVW stop-20(SP),R4
    CMP R4,R1
    BEQ built
    MOVW swap-24(SP),R4
    CMP R4,R1
    MOVW.EQ upper-12(SP),R0
    B build
built:
    MOVW nextA-4(SP),R1
    MOVW partial-8(SP),R0
    MOVW w+12(FP),R2
    ADD $2048,R2,R5
    MOVW m+16(FP),R14
    MOVW $2048,R12
    SUB $8,R12
    MOVW upper-12(SP),R11
    MOVW h-16(SP),R3
    MOVW stop-20(SP),R6
    MOVW swap-24(SP),R7
    AND $3,R14,R4
    CMP R6,R7
    BEQ halves
    CMP $6,R3
    BEQ emitFull
    CMP $0,R3
    BNE middle
    B first
halves:
    CMP $7,R3
    BEQ emitPair
    CMP $0,R3
    BNE pairMiddle
    B pairFirst

nextPair:
    MOVW h-16(SP),R3
    MOVW m+16(FP),R14
    TST $1,R3
    SUB.EQ R14<<2,R1
    ADD.EQ $2,R1
    SUB.NE $2,R1
    ADD $1,R3
    B advance
nextFull:
    MOVW h-16(SP),R3
    CMP $6,R3
    BEQ widen
    ADD $2,R3
advance:
    MOVW R1,nextA-4(SP)
    MOVW stop-20(SP),R1
    B stage

first:
    ADD $3,R14
    BIC $3,R14
    TST $1,R4
    ADD.NE $2048,R11
    CMP $1,R4
    BEQ first1
    CMP $2,R4
    BEQ first2
    CMP $3,R4
    BEQ first3
firstLoop:
    FORWARD(HEAD,A0,NOPART,B5)
    STORE
first3:
    REVERSE(HEAD,A0,NOPART,B5,NOPART)
    STORE
first2:
    FORWARD(HEAD,A0,NOPART,B5)
    STORE
first1:
    REVERSE(HEAD,A0,NOPART,B5,DEC4)
    STORE
    BNE firstLoop
    B nextFull

middle:
    ADD $3,R14
    BIC $3,R14
    TST $1,R4
    ADD.NE $2048,R11
    CMP $1,R4
    BEQ middle1
    CMP $2,R4
    BEQ middle2
    CMP $3,R4
    BEQ middle3
middleLoop:
    FORWARD(MID,A,PLUS,B5)
    STORE
middle3:
    REVERSE(MID,A,PLUS,B5,NOPART)
    STORE
middle2:
    FORWARD(MID,A,PLUS,B5)
    STORE
middle1:
    REVERSE(MID,A,PLUS,B5,DEC4)
    STORE
    BNE middleLoop
    B nextFull

emitFull:
    MOVW R5,R14
    MOVW dst+0(FP),R5
    SUB R5,R0,R4
    CMP $0,R4
    BEQ suffix
    MOVW R4>>3,R4
    AND $3,R4
wide:
    TST $1,R4
    ADD.NE $2048,R11
    CMP $1,R4
    BEQ wide1
    CMP $2,R4
    BEQ wide2
    CMP $3,R4
    BEQ wide3
wideLoop:
    FORWARD(FINAL,A,PLUS,B14)
    EMIT
wide3:
    REVERSE(FINAL,A,PLUS,B14,NOPART)
    EMIT
wide2:
    FORWARD(FINAL,A,PLUS,B14)
    EMIT
wide1:
    REVERSE(FINAL,A,PLUS,B14,NOPART)
    EMIT
    CMP R0,R5
    BNE wideLoop

    MOVW mode+20(FP),R3
    CMP $0,R3
    BEQ done
suffix:
    // Consume the last 512 (or 513) rows in place. The extension
    // table is live until the last store of these compact results.
    MOVW R14,R5
    MOVW $512,R14
    TST $4,R0
    ADD.NE $1,R14
    AND $3,R14,R4
    B middle
widen:
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R14
    ADD R14<<4,R5
    MOVW $512,R14
    TST $4,R5
    ADD.NE $1,R14
back:
    MOVM.DB.W (R0),[R8,R9]
    SUB.S $1,R14
    WORD $0xe6bf6078
    WORD $0xe6bf7079
    MOVW R8->16,R8
    MOVW R9->16,R9
    MOVM.DB.W [R6-R9],(R5)
    BNE back
done:
    RET

pairFirst:
    ADD $3,R14
    BIC $3,R14
    CMP $1,R4
    BEQ pairFirst1
    CMP $2,R4
    BEQ pairFirst2
    CMP $3,R4
    BEQ pairFirst3
pairFirstLoop:
    TAKE2(LOW,A0,NOPART,B5,NOPART)
    STORE
pairFirst3:
    TAKE2(LOW,A0,NOPART,B5,NOPART)
    STORE
pairFirst2:
    TAKE2(LOW,A0,NOPART,B5,NOPART)
    STORE
pairFirst1:
    TAKE2(LOW,A0,NOPART,B5,DEC4)
    STORE
    BNE pairFirstLoop
    B nextPair

pairMiddle:
    ADD $3,R14
    BIC $3,R14
    CMP $1,R4
    BEQ pairMiddle1
    CMP $2,R4
    BEQ pairMiddle2
    CMP $3,R4
    BEQ pairMiddle3
pairMiddleLoop:
    TAKE2(LOWMID,A,PLUS,B5,NOPART)
    STORE
pairMiddle3:
    TAKE2(LOWMID,A,PLUS,B5,NOPART)
    STORE
pairMiddle2:
    TAKE2(LOWMID,A,PLUS,B5,NOPART)
    STORE
pairMiddle1:
    TAKE2(LOWMID,A,PLUS,B5,DEC4)
    STORE
    BNE pairMiddleLoop
    B nextPair

emitPair:
    MOVW R5,R14
    MOVW dst+0(FP),R5
pairLast:
    CMP $1,R4
    BEQ pairLast1
    CMP $2,R4
    BEQ pairLast2
    CMP $3,R4
    BEQ pairLast3
pairLastLoop:
    TAKE2(LOWFINAL,A,PLUS,B14,NOPART)
    EMIT
pairLast3:
    TAKE2(LOWFINAL,A,PLUS,B14,NOPART)
    EMIT
pairLast2:
    TAKE2(LOWFINAL,A,PLUS,B14,NOPART)
    EMIT
pairLast1:
    TAKE2(LOWFINAL,A,PLUS,B14,NOPART)
    EMIT
    CMP R0,R5
    BNE pairLastLoop
    RET

seam:
    MOVW w+12(FP),R0
    SEVEN; G128
    ADD $28,R1
    SEVEN; CENTER(ac-28,bd-32); G128
    ADD $28,R1
    SIX; G64
    ADD $24,R1
    SIX; CENTER(ec-36,fd-40); G64
    ADD $24,R1
    SIX; FIX(ac-28,bd-32); FIX(ec-36,fd-40); G64
    MOVW partial-8(SP),R0
    MOVW nextA-4(SP),R1
    MOVW w+12(FP),R2
    MOVW dst+0(FP),R5
    MOVW m+16(FP),R4
    AND $3,R4
    ADD $2544,R2,R14
    ADD $1016,R2
    MOVW $504,R11
    MOVW $1016,R12
joined:
    CMP $1,R4
    BEQ joined1
    CMP $2,R4
    BEQ joined2
    CMP $3,R4
    BEQ joined3
joinedLoop:
    JOIN(NOPART)
    EMIT
joined3:
    JOIN(NOPART)
    EMIT
joined2:
    JOIN(NOPART)
    EMIT
joined1:
    JOIN(NOPART)
    EMIT
    CMP R0,R5
    BNE joinedLoop
    RET
