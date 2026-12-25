//go:build chainbench && !purego

#include "textflag.h"
#include "dot_macros_arm64.h"

// 4 addresses and 4 partial sums stay independent. Reuse the
// address registers once the corresponding B rows have been read.
#define ADDRESS(w,ix,v) \
	LSR $21, w, ix; \
	ADD ix<<4, R8, ix; \
	VLD1 (ix), [v.B16]
#define PREPARE(w,shift,tmp,f) \
	LSR $16, w, shift; \
	AND $65535, w, tmp; \
	LSLW shift, tmp, tmp; \
	FMOVD tmp, f

#define ADDR0 ADDRESS(R12,R16,V24)
#define PREP0 PREPARE(R12,R21,R16,F16)
#define DOT0 WORD $0x4f90e300 // SDOT V0.4S, V24.16B, V16.4B[0]
#define ADDR1 ADDRESS(R13,R17,V25)
#define PREP1 PREPARE(R13,R22,R17,F17)
#define DOT1 WORD $0x4f91e321 // SDOT V1.4S, V25.16B, V17.4B[0]
#define ADDR2 ADDRESS(R14,R19,V26)
#define PREP2 PREPARE(R14,R23,R19,F18)
#define DOT2 WORD $0x4f92e342 // SDOT V2.4S, V26.16B, V18.4B[0]
#define ADDR3 ADDRESS(R15,R20,V27)
#define PREP3 PREPARE(R15,R24,R20,F19)
#define DOT3 WORD $0x4f93e363 // SDOT V3.4S, V27.16B, V19.4B[0]
#define NEXT01 LDPW.P 16(R3), (R12, R13)
#define NEXT23 LDPW -8(R3), (R14, R15)
#define STAGED \
	ADDR0; ADDR1; ADDR2; PREP0; ADDR3; PREP1; \
	DOT0; PREP2; DOT1; PREP3; DOT2; DOT3

TEXT ·dotSerial4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define BENCH_GROUPS
#define ONLY_RENAME
TEXT ·dotRenamed4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef ONLY_RENAME

TEXT ·dotStaged4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define TWO_LOADS
TEXT ·dotPaired4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef TWO_LOADS

#define LOOKAHEAD
TEXT ·dotAhead4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef LOOKAHEAD

#define SINGLE_UPDATE
TEXT ·dotStride4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef SINGLE_UPDATE

// Fold the address addition into each 128-bit load from B.
#undef ADDR0
#undef ADDR1
#undef ADDR2
#undef ADDR3
#include "dot_indexed_arm64.h"
#define TWO_LOADS
TEXT ·dotScaled4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
#undef TWO_LOADS

#define VECTOR_WORDS
TEXT ·dotSplit4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"

#define FROM_VECTOR
TEXT ·dotExtract4(SB),NOSPLIT,$0-64
#include "dot_rows_arm64.h"
