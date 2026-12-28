#include "textflag.h"

// All operands below are register numbers, not 32-bit scalar values.
// Never touch R10. The nonzero frame preserves the caller's LR.
#define ADD16(d,n,m) WORD $(0xe6100f10+((n)<<16)+((d)<<12)+(m))
#define SUB16(d,n,m) WORD $(0xe6100f70+((n)<<16)+((d)<<12)+(m))
#define TWICE(x,y) ADD16(x,x,x); ADD16(y,y,y)
#define UNPACK3 \
    WORD $0xe68f3472; WORD $0xe68f5474; WORD $0xe68f7476; \
    WORD $0xe68f2072; WORD $0xe68f4074; WORD $0xe68f6076

// Natural 4-bit order. From rank n-1 to n the step is
// twice (B[k] - sum(B[:k])) for k=ctz(n). R1:R11 holds -sum(B[:k]).
#define DELTA(x,y) \
    ADD16(12,1,x); ADD16(14,11,y); SUB16(1,1,x); SUB16(11,11,y); \
    ADD16(x,12,12); ADD16(y,14,14)
#define ODD \
    ADD16(12,1,2); ADD16(14,11,3); MOVM.IA.W [R1,R11,R12,R14],(R0)
#define EVEN(x,y) ADD16(1,12,x); ADD16(11,14,y)
#define FOUR ODD; EVEN(4,5); ODD
#define EIGHT FOUR; EVEN(6,7); FOUR
#define SIXTEEN EIGHT; EVEN(8,9); EIGHT

// Five to seven inputs. R8:R9 is an even Gray rank, R11:R12 is
// the next odd one. Each odd update stores both slots. The frequent
// low three 2*B vectors stay live in R2:R3, R4:R5 and R6:R7.
#define LOW3 \
    MOVM.IA (R1),[R2,R4,R6]; UNPACK3; \
    ADD16(8,2,4); ADD16(9,3,5); ADD16(8,8,6); ADD16(9,9,7); \
    TWICE(2,3); TWICE(4,5); TWICE(6,7)
#define EXTRA(p) MOVW p(R1),R14; WORD $0xe688807e; WORD $0xe689947e
#define NEGATE MOVW $0,R14; SUB16(8,14,8); SUB16(9,14,9)
#define PLUS0 ADD16(11,8,2); ADD16(12,9,3); MOVM.IA.W [R8,R9,R11,R12],(R0)
#define MINUS0 SUB16(11,8,2); SUB16(12,9,3); MOVM.IA.W [R8,R9,R11,R12],(R0)
#define PLUS1 ADD16(8,11,4); ADD16(9,12,5)
#define MINUS1 SUB16(8,11,4); SUB16(9,12,5)
#define PLUS2 ADD16(8,11,6); ADD16(9,12,7)
#define MINUS2 SUB16(8,11,6); SUB16(9,12,7)
#define HIGHPLUS(p) \
    MOVW p(R1),R14; WORD $0xe68b807e; WORD $0xe68c947e; \
    WORD $0xe688807e; WORD $0xe689947e
#define HIGHMINUS(p) \
    MOVW p(R1),R14; WORD $0xe68f807e; WORD $0xe68f947e; \
    TWICE(8,9); SUB16(8,11,8); SUB16(9,12,9)
#define STRIP(x) PLUS0; PLUS1; MINUS0; x; PLUS0; MINUS1; MINUS0
#define G16 STRIP(PLUS2); HIGHPLUS(12); STRIP(MINUS2)
#define H16 STRIP(PLUS2); HIGHMINUS(12); STRIP(MINUS2)
#define G32 G16; HIGHPLUS(16); H16
#define H32 G16; HIGHMINUS(16); H16
#define G64 G32; HIGHPLUS(20); H32
#define G128 G64; HIGHPLUS(24); G32; HIGHMINUS(20); H32

// Common readers. Each table slot stores (0,2) and (1,3) as halfwords.
#define PLUS ADD16(8,8,6); ADD16(9,9,7)
#define STORE MOVM.IA.W [R8,R9],(R0)
#define EMIT \
    WORD $0xe6bf6078; WORD $0xe6bf7079; MOVW R8->16,R8; MOVW R9->16,R9; \
    MOVM.IA.W [R6-R9],(R5)
