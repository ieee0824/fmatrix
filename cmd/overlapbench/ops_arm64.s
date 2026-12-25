//go:build chainbench && !purego

#include "textflag.h"

// R4..R11 are eight independent destinations. In the Go syntax the
// second source of MADDW is the addend. R13 and R14 come from memory.
// 0x4f90e300+d = SDOT Vd.4S, V24.16B, V16.4B[0]. Use V0..V7 for B
// and V8..V15 for the extra vector side of the same-unit control.

#define EIGHT_B \
    WORD $0x4f90e300; \
    WORD $0x4f90e301; \
    WORD $0x4f90e302; \
    WORD $0x4f90e303; \
    WORD $0x4f90e304; \
    WORD $0x4f90e305; \
    WORD $0x4f90e306; \
    WORD $0x4f90e307

#define EIGHT_M \
    MADDW R13, R4, R14, R4; \
    MADDW R13, R5, R14, R5; \
    MADDW R13, R6, R14, R6; \
    MADDW R13, R7, R14, R7; \
    MADDW R13, R8, R14, R8; \
    MADDW R13, R9, R14, R9; \
    MADDW R13, R10, R14, R10; \
    MADDW R13, R11, R14, R11

#define EIGHT_A \
    ADDW R13<<2, R4, R4; \
    ADDW R13<<2, R5, R5; \
    ADDW R13<<2, R6, R6; \
    ADDW R13<<2, R7, R7; \
    ADDW R13<<2, R8, R8; \
    ADDW R13<<2, R9, R9; \
    ADDW R13<<2, R10, R10; \
    ADDW R13<<2, R11, R11

#define EIGHT_V \
    WORD $0x4f90e308; \
    WORD $0x4f90e309; \
    WORD $0x4f90e30a; \
    WORD $0x4f90e30b; \
    WORD $0x4f90e30c; \
    WORD $0x4f90e30d; \
    WORD $0x4f90e30e; \
    WORD $0x4f90e30f

#define REPEAT8(x) x; x; x; x; x; x; x; x
#define REPEAT16(x) REPEAT8(x); REPEAT8(x)

#define FULL_B REPEAT16(EIGHT_B)
#define FULL_M REPEAT16(EIGHT_M)
#define FULL_A REPEAT16(EIGHT_A)
#define FULL_V REPEAT16(EIGHT_V)

#define WEAVE_M \
    MADDW R13, R4, R14, R4; WORD $0x4f90e300; \
    MADDW R13, R5, R14, R5; WORD $0x4f90e301; \
    MADDW R13, R6, R14, R6; WORD $0x4f90e302; \
    MADDW R13, R7, R14, R7; WORD $0x4f90e303; \
    MADDW R13, R8, R14, R8; WORD $0x4f90e304; \
    MADDW R13, R9, R14, R9; WORD $0x4f90e305; \
    MADDW R13, R10, R14, R10; WORD $0x4f90e306; \
    MADDW R13, R11, R14, R11; WORD $0x4f90e307
#define FULL_MH REPEAT8(EIGHT_M); REPEAT8(EIGHT_B)
#define FULL_MX REPEAT8(WEAVE_M)

#define WEAVE_A \
    ADDW R13<<2, R4, R4; WORD $0x4f90e300; \
    ADDW R13<<2, R5, R5; WORD $0x4f90e301; \
    ADDW R13<<2, R6, R6; WORD $0x4f90e302; \
    ADDW R13<<2, R7, R7; WORD $0x4f90e303; \
    ADDW R13<<2, R8, R8; WORD $0x4f90e304; \
    ADDW R13<<2, R9, R9; WORD $0x4f90e305; \
    ADDW R13<<2, R10, R10; WORD $0x4f90e306; \
    ADDW R13<<2, R11, R11; WORD $0x4f90e307
#define FULL_AH REPEAT8(EIGHT_A); REPEAT8(EIGHT_B)
#define FULL_AX REPEAT8(WEAVE_A)

#define WEAVE_V \
    WORD $0x4f90e308; WORD $0x4f90e300; \
    WORD $0x4f90e309; WORD $0x4f90e301; \
    WORD $0x4f90e30a; WORD $0x4f90e302; \
    WORD $0x4f90e30b; WORD $0x4f90e303; \
    WORD $0x4f90e30c; WORD $0x4f90e304; \
    WORD $0x4f90e30d; WORD $0x4f90e305; \
    WORD $0x4f90e30e; WORD $0x4f90e306; \
    WORD $0x4f90e30f; WORD $0x4f90e307
#define FULL_VH REPEAT8(EIGHT_V); REPEAT8(EIGHT_B)
#define FULL_VX REPEAT8(WEAVE_V)

TEXT ·dotOnly(SB),NOSPLIT,$0-24
#define FIRST FULL_B
#include "loop_arm64.h"

TEXT ·macOnly(SB),NOSPLIT,$0-24
#define FIRST FULL_M
#include "loop_arm64.h"

TEXT ·addOnly(SB),NOSPLIT,$0-24
#define FIRST FULL_A
#include "loop_arm64.h"

TEXT ·vecOnly(SB),NOSPLIT,$0-24
#define FIRST FULL_V
#include "loop_arm64.h"

TEXT ·macThenDot(SB),NOSPLIT,$0-24
#define FIRST FULL_M
#define SECOND FULL_B
#include "loop_arm64.h"

TEXT ·dotThenMac(SB),NOSPLIT,$0-24
#define FIRST FULL_B
#define SECOND FULL_M
#include "loop_arm64.h"

TEXT ·macHalf(SB),NOSPLIT,$0-24
#define FIRST FULL_MH
#define SECOND FULL_MH
#include "loop_arm64.h"

TEXT ·macMix(SB),NOSPLIT,$0-24
#define FIRST FULL_MX
#define SECOND FULL_MX
#include "loop_arm64.h"

TEXT ·addThenDot(SB),NOSPLIT,$0-24
#define FIRST FULL_A
#define SECOND FULL_B
#include "loop_arm64.h"

TEXT ·dotThenAdd(SB),NOSPLIT,$0-24
#define FIRST FULL_B
#define SECOND FULL_A
#include "loop_arm64.h"

TEXT ·addHalf(SB),NOSPLIT,$0-24
#define FIRST FULL_AH
#define SECOND FULL_AH
#include "loop_arm64.h"

TEXT ·addMix(SB),NOSPLIT,$0-24
#define FIRST FULL_AX
#define SECOND FULL_AX
#include "loop_arm64.h"

TEXT ·vecThenDot(SB),NOSPLIT,$0-24
#define FIRST FULL_V
#define SECOND FULL_B
#include "loop_arm64.h"

TEXT ·dotThenVec(SB),NOSPLIT,$0-24
#define FIRST FULL_B
#define SECOND FULL_V
#include "loop_arm64.h"

TEXT ·vecHalf(SB),NOSPLIT,$0-24
#define FIRST FULL_VH
#define SECOND FULL_VH
#include "loop_arm64.h"

TEXT ·vecMix(SB),NOSPLIT,$0-24
#define FIRST FULL_VX
#define SECOND FULL_VX
#include "loop_arm64.h"

#include "capacity_arm64.h"
