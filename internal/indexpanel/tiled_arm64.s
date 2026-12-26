//go:build !purego

#include "textflag.h"
#define PACKED_COLUMNS
TEXT ·columnRows(SB),NOSPLIT,$0-56
#include "table_rows_arm64.h"

#define NARROW_ONLY
TEXT ·narrowRows(SB),NOSPLIT,$0-56
#include "table_rows_arm64.h"

#define ONE_SLOT
TEXT ·singleRows(SB),NOSPLIT,$0-56
#include "table_rows_arm64.h"
