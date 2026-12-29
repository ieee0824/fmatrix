//go:build arm.6 && !purego && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

#include "sign_shift48_kernel.h"
#define GAP 1016

TEXT ·signShift48ARM(SB),NOSPLIT,$20-20
    MOVW b+8(FP),R1
    MOVW $0,R3
    MOVW R3,dx-4(SP)
    MOVW R3,dy-8(SP)
wide:
    MOVW R3,phase-12(SP)
    MOVW w+12(FP),R0
    PAIR6
    PAIR6
    PAIR6
    PAIR6
#include "sign_shift48_read.h"
