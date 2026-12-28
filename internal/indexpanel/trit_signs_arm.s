//go:build arm.6 && !purego && (!armprobe || signsprobe && tritprobe && code16probe && statesprobe)

#define ENTRY ·tritSignsARM
#define STEP2 20
#define STEP4 20
#define STEP8 20
#define OFFSET ADD R3,R1
#include "trit_signs_layout.h"
