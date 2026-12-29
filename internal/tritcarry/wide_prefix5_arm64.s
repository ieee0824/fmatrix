//go:build !purego

#include "textflag.h"

// Absolute -128 still has its high bit set. Unsigned maxima retain it.
// Four independent reductions keep validation off the product chains.
#define CHECK(a,b,c,d) \
    VABS a.B16,V29.B16; VABS b.B16,V30.B16; VABS c.B16,V31.B16; \
    VUMAX V29.B16,V25.B16,V25.B16; VABS d.B16,V29.B16; \
    VUMAX V30.B16,V26.B16,V26.B16; VUMAX V31.B16,V27.B16,V27.B16; \
    VUMAX V29.B16,V28.B16,V28.B16
#define STEP(k,a,b,c,d) \
    CHECK(a,b,c,d); \
    VMLA k.B16,a.B16,V16.B16; VMLA k.B16,b.B16,V17.B16; \
    VMLA k.B16,c.B16,V18.B16; VMLA k.B16,d.B16,V19.B16

TEXT ·packPrefix5NEON(SB),NOSPLIT,$0-33
#define FINAL_TRIT 87
#include "wide_prefix5_body.h"
#undef FINAL_TRIT

TEXT ·packShortNEON(SB),NOSPLIT,$0-33
#define FINAL_TRIT 84
#include "wide_prefix5_body.h"
#undef FINAL_TRIT

TEXT ·pack28NEON(SB),NOSPLIT,$0-33
#define FINAL_TRIT 84
#define RADIX_28
#include "wide_prefix5_body.h"
#undef RADIX_28
#undef FINAL_TRIT
