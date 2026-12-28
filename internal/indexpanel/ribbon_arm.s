//go:build arm.6 && armprobe && ribbonprobe && !purego

#include "textflag.h"

// R11 counts forwards through aligned words. R1 counts backwards
// through signed headers, unsigned repeat counts and unsigned tails.
// R14 holds the fixed initial value pointer, R12 the remaining count.
#define LOAD MOVM.IA (R14),[R8,R9]
#define GET WORD $0xe18260d5
#define SUM WORD $0xe6188f16; WORD $0xe6199f17
#define SINGLE MOVBU.W -1(R1),R5; MOVW R5<<3,R5; GET; SUM
#define PROMOTE WORD $0xe6bf6078; MOVW R8->16,R7; WORD $0xe6bf8079; MOVW R9->16,R9
#define SAVE MOVM.IA.W [R6-R9],(R0)
#define FINISH PROMOTE; SAVE
#define AGAIN CMP R11,R1; BNE row; RET
#define A AND R4<<3,R3,R5
#define B0 AND R4>>5,R3,R5
#define C AND R4>>13,R3,R5
#define D AND R4>>21,R3,R5
#define WORDS MOVW.P 4(R11),R4; A; GET; B0; SUM; GET; C; SUM; GET; D; SUM; GET
#define W1 SINGLE
#define W2 W1; SINGLE
#define W3 W2; SINGLE
#define W4 WORDS; SUM
#define W5 W4; SINGLE
#define W6 W5; SINGLE
#define W7 W6; SINGLE
#define W8 W4; W4

// Every target is exactly five words after its predecessor. Spare
// entries return. The compiler-constructed streams only use the 49
// assigned negative headers. Build the mask without a literal pool.
#define TO(label) B label; WORD $0; WORD $0; WORD $0; WORD $0
#define COUNT(label) MOVBU.W -1(R1),R12; B label; WORD $0; WORD $0; WORD $0
#define STOP RET; WORD $0; WORD $0; WORD $0; WORD $0
#define STOP8 STOP; STOP; STOP; STOP; STOP; STOP; STOP; STOP
#define FOUR(w,first,second,third,fourth) \
fourth: w; FINISH; LOAD; \
third: w; FINISH; LOAD; \
second: w; FINISH; LOAD; \
first: w; FINISH; AGAIN
#define REPEAT(loop) PROMOTE; loop: SAVE; SUB.S $1,R12; BNE loop; AGAIN

TEXT ·ribbonRowsARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R11
    MOVW table+8(FP),R2
    MOVW bias+12(FP),R14
    MOVW size+16(FP),R1
    ADD R11,R1
    MOVW $255,R3
    MOVW R3<<3,R3
row:
    MOVB.W -1(R1),R12
    LOAD
    SUB.S $4,R12
    BLT tail
words:
    WORDS
    SUB.S $4,R12
    SUM
    BGE words
tail:
    ADD R12<<2,R12
    WORD $0xe04ff10c // SUB PC,PC,R12,LSL #2
    WORD $0; WORD $0; WORD $0; WORD $0; WORD $0; WORD $0
    SINGLE; SINGLE; SINGLE
    FINISH
    AGAIN
    WORD $0; WORD $0
    // -2..-33. Same width, increasing row count.
    TO(a1); TO(a2); TO(a3); TO(a4)
    TO(b1); TO(b2); TO(b3); TO(b4)
    TO(c1); TO(c2); TO(c3); TO(c4)
    TO(d1); TO(d2); TO(d3); TO(d4)
    TO(e1); TO(e2); TO(e3); TO(e4)
    TO(f1); TO(f2); TO(f3); TO(f4)
    TO(g1); TO(g2); TO(g3); TO(g4)
    TO(h1); TO(h2); TO(h3); TO(h4)
    // -34..-42. Read the repeat count before any tail IDs.
    COUNT(z0); COUNT(z1); COUNT(z2); COUNT(z3); COUNT(z4)
    COUNT(z5); COUNT(z6); COUNT(z7); COUNT(z8)
    // -43..-56. First 2, then 4 rows for each width (1..7).
    STOP; TO(x14); TO(x22); TO(x24); STOP; TO(x34)
    STOP; STOP; STOP; TO(x54); TO(x62); TO(x64); STOP; TO(x74)
    // -57..-128.
    STOP8; STOP8; STOP8; STOP8; STOP8; STOP8; STOP8; STOP8; STOP8

    FOUR(W1,a1,a2,a3,a4)
    FOUR(W2,b1,b2,b3,b4)
    FOUR(W3,c1,c2,c3,c4)
    FOUR(W4,d1,d2,d3,d4)
    FOUR(W5,e1,e2,e3,e4)
    FOUR(W6,f1,f2,f3,f4)
    FOUR(W7,g1,g2,g3,g4)
    FOUR(W8,h1,h2,h3,h4)

z0: REPEAT(r0)
z1: W1; REPEAT(r1)
z2: W2; REPEAT(r2)
z3: W3; REPEAT(r3)
z4: W4; REPEAT(r4)
z5: W5; REPEAT(r5)
z6: W6; REPEAT(r6)
z7: W7; REPEAT(r7)
z8: W8; REPEAT(r8)

// A promoted row only changes R6 through R9. R4 keeps the unused
// IDs in a partially consumed word across the row boundary.
#define START MOVW.P 4(R11),R4
#define NEXT FINISH; LOAD
#define T1 START; A; GET; SUM
#define T2 START; A; GET; B0; SUM; GET; SUM
#define T3 START; A; GET; B0; SUM; GET; C; SUM; GET; SUM
#define U1 D; GET; SUM
#define U2 C; GET; D; SUM; GET; SUM
#define U3 B0; GET; C; SUM; GET; D; SUM; GET; SUM
x14:
    T1; NEXT
    B0; GET; SUM; NEXT
    C; GET; SUM; NEXT
    U1; FINISH; AGAIN
x24:
    T2; NEXT; U2; NEXT
x22:
    T2; NEXT; U2; FINISH; AGAIN
x34:
    T3; NEXT
    U1; T2; NEXT
    U2; T1; NEXT
    U3; FINISH; AGAIN
x54:
    W4; T1; NEXT
    U3; T2; NEXT
    U2; T3; NEXT
    U1; W4; FINISH; AGAIN
x64:
    W4; T2; NEXT; U2; W4; NEXT
x62:
    W4; T2; NEXT; U2; W4; FINISH; AGAIN
x74:
    W4; T3; NEXT
    U1; W4; T2; NEXT
    U2; W4; T1; NEXT
    U3; W4; FINISH; AGAIN
