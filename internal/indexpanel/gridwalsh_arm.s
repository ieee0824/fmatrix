//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && !purego

#include "textflag.h"

// In-place FWHT of 2, 4, ..., 256 four-lane vectors. R11 keeps the
// beginning and R12 the end. Every stage reads and writes n entries.
TEXT ·gridWalshARM(SB),NOSPLIT,$0-8
#include "gridwalsh_stages_arm.h"
gridHalve:
    MOVM.IA (R11),[R6,R7]
    WORD $0xe6346f76 // SHSUB16 R6,R4,R6
    WORD $0xe6357f77 // SHSUB16 R7,R5,R7
    MOVM.IA.W [R6,R7],(R11)
    CMP R12,R11
    BNE gridHalve
    RET
