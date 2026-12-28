//go:build arm.6 && armprobe && octetprobe && !purego

#include "textflag.h"

// R3 combines the original bytes, including all rejected high bits.
// Interleave the independent multiplies with validation of later words.
#define FOUR \
    MOVM.IA.W (R1),[R4-R9,R11,R12]; \
    ORR R4,R3; ORR R5,R3; ORR R5<<4,R4; MUL R14,R4,R4; \
    ORR R6,R3; ORR R7,R3; ORR R7<<4,R6; MUL R14,R6,R6; \
    ORR R8,R3; ORR R9,R3; ORR R9<<4,R8; MUL R14,R8,R8; \
    ORR R11,R3; ORR R12,R3; ORR R12<<4,R11; MUL R14,R11,R11
#define WRITE(label) \
    MOVW R6>>24,R6; ORR R6<<8,R4; ORR R8<<16,R4; \
    AND $0xff000000,R11; ORR R11,R4; MOVW.P R4,4(R0); \
    SUB.S $1,R2; BNE label; MOVW R3,ret+16(FP); RET

TEXT ·octetARM(SB),NOSPLIT,$4-20
    MOVW dst+0(FP),R0
    MOVW src+4(FP),R1
    MOVW blocks+8(FP),R2
    MOVBU rotate+12(FP),R3
    MOVW $0x01020408,R14
    CMP $0,R3
    MOVW $0,R3
    BNE rotor
straight:
    FOUR
    MOVW R4>>24,R4
    MOVW R8>>24,R8
    WRITE(straight)
rotor:
    FOUR
    MOVW $0,R5
    SUB R4>>24,R5,R4
    SUB R8>>24,R5,R8
    AND $255,R4
    AND $255,R8
    WRITE(rotor)
