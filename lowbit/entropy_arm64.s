//go:build !purego

#include "textflag.h"

// Four independent state transitions, followed by ordered refills.
// Only immutable streams created by the Go encoder are accepted.
// In particular there is one readable guard word after the payload.
#define INVERSE(s,t) \
 LSRW $12,s,s; \
 UBFXW $12,t,$12,R14; \
 ANDW $4095,t,R15; \
 ADDW $1,R14; \
 MADDW R14,R15,s,s

#define REFILL(s) \
 MOVHU (R3)(R9<<1),R16; \
 CMPW $65536,s; \
 ORRW s<<16,R16,R16; \
 CINC LO,R9,R9; \
 CSELW LO,R16,s,s

#define STEP4(a,b,c,d) \
 ANDW $4095,a,R10; \
 ANDW $4095,b,R11; \
 ANDW $4095,c,R12; \
 ANDW $4095,d,R13; \
 MOVWU (R1)(R10<<2),R10; \
 MOVWU (R1)(R11<<2),R11; \
 MOVWU (R1)(R12<<2),R12; \
 MOVWU (R1)(R13<<2),R13; \
 INVERSE(a,R10); \
 INVERSE(b,R11); \
 INVERSE(c,R12); \
 INVERSE(d,R13); \
 LSRW $24,R10,R10; \
 LSRW $24,R11,R11; \
 LSRW $24,R12,R12; \
 ORRW R11<<8,R10,R10; \
 ORRW R12<<16,R10,R10; \
 ANDW $0xff000000,R13,R13; \
 ORRW R13,R10,R10; \
 MOVW.P R10,4(R0); \
 REFILL(a); \
 REFILL(b); \
 REFILL(c); \
 REFILL(d)

TEXT ·decodeWords(SB), NOSPLIT, $0-48
 MOVD dst+0(FP),R0
 MOVD table+8(FP),R1
 MOVD state+16(FP),R2
 MOVD words+24(FP),R3
 MOVD groups+32(FP),R4
 LDPW (R2),(R5,R6)
 LDPW 8(R2),(R7,R8)
 MOVD ZR,R9
loop:
 STEP4(R5,R6,R7,R8)
 SUBS $1,R4
 BNE loop
 STPW (R5,R6),(R2)
 STPW (R7,R8),8(R2)
 MOVD R9,ret+40(FP)
 RET

TEXT ·decodeWords8(SB), NOSPLIT, $0-48
 MOVD dst+0(FP),R0
 MOVD table+8(FP),R1
 MOVD state+16(FP),R2
 MOVD words+24(FP),R3
 MOVD groups+32(FP),R4
 LDPW (R2),(R5,R6)
 LDPW 8(R2),(R7,R8)
 LDPW 16(R2),(R19,R20)
 LDPW 24(R2),(R21,R22)
 MOVD ZR,R9
loop:
 STEP4(R5,R6,R7,R8)
 STEP4(R19,R20,R21,R22)
 SUBS $1,R4
 BNE loop
 STPW (R5,R6),(R2)
 STPW (R7,R8),8(R2)
 STPW (R19,R20),16(R2)
 STPW (R21,R22),24(R2)
 MOVD R9,ret+40(FP)
 RET

// Two of the four banks stay in integer registers. Alternate the
// other two in slots 0..3 and 8..11 of the private cursor.
TEXT ·decodeWords16(SB), NOSPLIT, $0-48
 MOVD dst+0(FP),R0
 MOVD table+8(FP),R1
 MOVD state+16(FP),R2
 MOVD words+24(FP),R3
 MOVD groups+32(FP),R4
 LDPW 16(R2),(R19,R20)
 LDPW 24(R2),(R21,R22)
 LDPW 48(R2),(R23,R24)
 LDPW 56(R2),(R25,R26)
 MOVD ZR,R9
loop:
 LDPW (R2),(R5,R6)
 LDPW 8(R2),(R7,R8)
 STEP4(R5,R6,R7,R8)
 STPW (R5,R6),(R2)
 STPW (R7,R8),8(R2)
 STEP4(R19,R20,R21,R22)
 LDPW 32(R2),(R5,R6)
 LDPW 40(R2),(R7,R8)
 STEP4(R5,R6,R7,R8)
 STPW (R5,R6),32(R2)
 STPW (R7,R8),40(R2)
 STEP4(R23,R24,R25,R26)
 SUBS $1,R4
 BNE loop
 STPW (R19,R20),16(R2)
 STPW (R21,R22),24(R2)
 STPW (R23,R24),48(R2)
 STPW (R25,R26),56(R2)
 MOVD R9,ret+40(FP)
 RET
