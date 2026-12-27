//go:build arm.6 && armprobe && zeroprobe

#include "textflag.h"

// The C wrapper preserves r4-r11 and the caller's stack. Keep this
// function free of stack growth and return via the saved link register.
TEXT ·board(SB),NOSPLIT|NOFRAME,$0
    MOVW $0x00d00000, R13
    MOVW R14, 0(R13)
    MOVW $0x00d80000, g
    MOVW $0x00840000, R0
    MOVW R0, 8(g)
    BL ·dispatch(SB)
    MOVW 0(R13), R14
    RET
