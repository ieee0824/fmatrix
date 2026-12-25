// Counts are 128*(1+groups) - remaining. A nonempty segment
// cannot initially compare equal to 128. After the final octet,
// R2 is already the negated number of remaining ordinary words.
    SUB.S $128,R2
    BLT rawSuffix
rawPrefix:
    PAIRED8
#ifndef WALK_ANCHORS
    MOVW base-28(SP),R0
#endif
    SUB.S $128,R2
    BGT rawPrefix
#ifdef WALK_ANCHORS
    MOVW base-28(SP),R0
#endif
    BEQ seen
rawSuffix:
    ADD.S $4,R2
    BGT rawRest
rawFour:
    OFFSET4
    OFFSET4
    OFFSET4
    OFFSET4
    ADD.S $4,R2
    BLE rawFour
rawRest:
    SUB.S $4,R2
    BEQ seen
rawOne:
    OFFSET4
    ADD.S $1,R2
    BNE rawOne
