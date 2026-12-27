//go:build arm.6 && armprobe && unionprobe && !purego

#include "textflag.h"

#define ENTRY ·unionRows
#define INIT
#define ITEM(n,high) MOVW.P 4(R2),R4

#include "union_rows_arm.h"
