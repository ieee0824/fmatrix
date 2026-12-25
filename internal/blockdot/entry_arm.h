#ifdef DIRECT_CHOICE
#include "direct_entry_arm.h"
#else
// ADD R12<<2,PC,PC uses the current A32 address plus eight.
// Exactly nine instructions per OFFSET4. tools/armprobe/entry.py
// checks the linked words before boot, then each observed target.
#ifdef DIRECT_WORDS
    AND $127,R2,R12
    ADD R12<<2,R15,R15
    WORD $0xe1a00000
    WORD $0xe1a00000
#else
    SUB.S $1024,R2
    BLT jumpSuffix
jumpPrefix:
    PAIRED8
    SUB.S $1024,R2
    BGT jumpPrefix
    MOVW base-28(SP),R0
    BEQ seen
jumpSuffix:
    AND $63,R2,R12
    ADD R12<<2,R15,R15
    WORD $0xe1a00000
#endif
jumpEight:
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
#ifdef DIRECT_WORDS
    SUB.S $128,R2
    BGE jumpEight
#else
    ADD.S $64,R2
    BLT jumpEight
#endif
#endif
