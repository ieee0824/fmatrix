// Included at the end of ops_arm64.s. SDOT always takes V24 and the
// low four bytes of V16. Only the destination number changes.
// All counters are multiples of the number of independent destinations.
#define DOT1(i) WORD $(0x4f90e300 + ((i) & 15))
#define DOT2(i) DOT1(i); DOT1(i+1)
#define DOT4(i) DOT2(i); DOT2(i+2)
#define DOT8(i) DOT4(i); DOT4(i+4)
#define DOT16(i) DOT8(i); DOT8(i+8)

#define ONE_EIGHT REPEAT8(DOT1(0))
#define TWO_EIGHT DOT2(0); DOT2(0); DOT2(0); DOT2(0)
#define FOUR_EIGHT DOT4(0); DOT4(0)
#define SIXTEEN REPEAT8(DOT16(0))

#define OP_M(r) MADDW R13, r, R14, r
#define OP_A(r) ADDW R13<<2, r, r

// Insert one operation from each of eight independent scalar chains.
// Each is followed by 'step' SDOTs, wrapping from V15 back to V0.
#define INTERVAL(op,block,step,first) \
    op(R4); block(first); \
    op(R5); block(first+step); \
    op(R6); block(first+2*step); \
    op(R7); block(first+3*step); \
    op(R8); block(first+4*step); \
    op(R9); block(first+5*step); \
    op(R10); block(first+6*step); \
    op(R11); block(first+7*step)

#define FILL_8(op) INTERVAL(op,DOT16,16,0)
#define FILL_16(op) INTERVAL(op,DOT8,8,0); INTERVAL(op,DOT8,8,0)
#define FILL_32(op) FOUR_TIMES(INTERVAL(op,DOT4,4,0))
#define FILL_64(op) REPEAT8(INTERVAL(op,DOT2,2,0))
#define EVERY_DOT(op) INTERVAL(op,DOT1,1,0); INTERVAL(op,DOT1,1,8)
#define FOUR_TIMES(x) x; x; x; x
#define M64 FOUR_TIMES(EVERY_DOT(OP_M))
#define A64 FOUR_TIMES(EVERY_DOT(OP_A))
#define FILL_128(op) REPEAT8(EVERY_DOT(op))

TEXT ·dot1(SB),NOSPLIT,$0-24
#define FIRST REPEAT16(ONE_EIGHT)
#include "loop_arm64.h"

TEXT ·dot2(SB),NOSPLIT,$0-24
#define FIRST REPEAT16(TWO_EIGHT)
#include "loop_arm64.h"

TEXT ·dot4(SB),NOSPLIT,$0-24
#define FIRST REPEAT16(FOUR_EIGHT)
#include "loop_arm64.h"

TEXT ·dot16(SB),NOSPLIT,$0-24
#define FIRST SIXTEEN
#include "loop_arm64.h"

TEXT ·vecRound(SB),NOSPLIT,$0-24
#define FIRST SIXTEEN
#define SECOND SIXTEEN
#include "loop_arm64.h"

TEXT ·macThenDot16(SB),NOSPLIT,$0-24
#define FIRST FULL_M
#define SECOND SIXTEEN
#include "loop_arm64.h"

TEXT ·dotThenMac16(SB),NOSPLIT,$0-24
#define FIRST SIXTEEN
#define SECOND FULL_M
#include "loop_arm64.h"

TEXT ·macMix16(SB),NOSPLIT,$0-24
#define FIRST M64
#define SECOND M64
#include "loop_arm64.h"

TEXT ·macPlus8(SB),NOSPLIT,$0-24
#define FIRST FILL_8(OP_M)
#include "loop_arm64.h"

TEXT ·macPlus16(SB),NOSPLIT,$0-24
#define FIRST FILL_16(OP_M)
#include "loop_arm64.h"

TEXT ·macPlus32(SB),NOSPLIT,$0-24
#define FIRST FILL_32(OP_M)
#include "loop_arm64.h"

TEXT ·macPlus64(SB),NOSPLIT,$0-24
#define FIRST FILL_64(OP_M)
#include "loop_arm64.h"

TEXT ·macPlus128(SB),NOSPLIT,$0-24
#define FIRST FILL_128(OP_M)
#include "loop_arm64.h"

TEXT ·addThenDot16(SB),NOSPLIT,$0-24
#define FIRST FULL_A
#define SECOND SIXTEEN
#include "loop_arm64.h"

TEXT ·dotThenAdd16(SB),NOSPLIT,$0-24
#define FIRST SIXTEEN
#define SECOND FULL_A
#include "loop_arm64.h"

TEXT ·addMix16(SB),NOSPLIT,$0-24
#define FIRST A64
#define SECOND A64
#include "loop_arm64.h"

TEXT ·addPlus8(SB),NOSPLIT,$0-24
#define FIRST FILL_8(OP_A)
#include "loop_arm64.h"

TEXT ·addPlus16(SB),NOSPLIT,$0-24
#define FIRST FILL_16(OP_A)
#include "loop_arm64.h"

TEXT ·addPlus32(SB),NOSPLIT,$0-24
#define FIRST FILL_32(OP_A)
#include "loop_arm64.h"

TEXT ·addPlus64(SB),NOSPLIT,$0-24
#define FIRST FILL_64(OP_A)
#include "loop_arm64.h"

TEXT ·addPlus128(SB),NOSPLIT,$0-24
#define FIRST FILL_128(OP_A)
#include "loop_arm64.h"
