//go:build arm.6 && !purego && (!armprobe || signsprobe && tritprobe && code16probe && statesprobe)

#define ENTRY ·tritPlanesARM
#define STEP2 2
#define STEP4 4
#define STEP8 8
// One group of start offsets for each row in this band.
#define OFFSET MULA R3,R14,R1,R1
#include "trit_signs_layout.h"
