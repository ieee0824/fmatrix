// Included after the octet controls so that the arithmetic, loads of
// dense ranges, descriptors and row traversal stay unchanged.

#define FRAME_ROWS
TEXT ·frameFour(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"

#define FRAME_DOUBLE
TEXT ·frameEight(SB),NOSPLIT,$32-32
#include "stream_rows_arm.h"
