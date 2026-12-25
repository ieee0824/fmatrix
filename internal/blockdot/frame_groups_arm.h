// Included after the octet controls so that the arithmetic, loads of
// dense ranges, descriptors and row traversal stay unchanged.

// Read the four indices first in the stream, but use them in reverse
// order: the last LDRB steps to the following 12-byte quartet. Both
// weights from one aligned word stay in R14 until the second SXTB16.
// On entry R0 is B + 16*leader, R1 is at the four unsigned offsets.
#define AT_BYTE(off) \
    MOVBU off(R1),R12; \
    ADD R12<<4,R0,R12; \
    MOVM.IA (R12), [R7-R9,R11]
#define ODD_PAIR(off) \
    MOVW off(R1),R14; \
    WORD $0xe68fc47e; \
    WORD $0xe703371c; \
    WORD $0xe704481c; \
    WORD $0xe705591c; \
    WORD $0xe7066b1c
#define EVEN_PAIR \
    WORD $0xe68fe07e; \
    ACC4
#define QUARTET \
    AT_BYTE(3); ODD_PAIR(8); \
    AT_BYTE(2); EVEN_PAIR; \
    AT_BYTE(1); ODD_PAIR(4); \
    MOVBU.P 12(R1),R12; \
    ADD R12<<4,R0,R12; \
    MOVM.IA (R12), [R7-R9,R11]; \
    EVEN_PAIR

#define FRAME_ROWS
TEXT ·frameFour(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"

#define FRAME_DOUBLE
TEXT ·frameEight(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
