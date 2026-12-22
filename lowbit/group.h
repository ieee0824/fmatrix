// The input and scale pointers advance across all strips. Each strip
// starts at the beginning of the vector and its per-group corrections.
// Finish each dot before conversion. The multiply and add must round
// separately to match the sequential reference.
#define GROUP_SETUP \
 MOVD dst+0(FP),R0; \
 MOVD data+8(FP),R1; \
 MOVD x+16(FP),R2; \
 MOVD sums+24(FP),R3; \
 MOVD scales+32(FP),R4; \
 MOVD strips+40(FP),R5; \
 MOVD groups+48(FP),R6; \
 MOVD blocks+56(FP),R7; \
 MOVD last+64(FP),R8

#define GROUP_PAIR \
strip: \
 MOVD R6,R9; \
 MOVD R2,R10; \
 MOVD R3,R11; \
 VEOR V18.B16,V18.B16,V18.B16; \
 VEOR V19.B16,V19.B16,V19.B16; \
next: \
 CMP $1,R9; \
 CSEL EQ,R8,R7,R12; \
 VEOR V0.B16,V0.B16,V0.B16; \
 VEOR V1.B16,V1.B16,V1.B16

#define GROUP_BEGIN \
 GROUP_PAIR; \
 VEOR V2.B16,V2.B16,V2.B16; \
 VEOR V3.B16,V3.B16,V3.B16; \
 VEOR V4.B16,V4.B16,V4.B16; \
 VEOR V5.B16,V5.B16,V5.B16; \
 VEOR V6.B16,V6.B16,V6.B16; \
 VEOR V7.B16,V7.B16,V7.B16

#define APPLY_SCALES \
 VFMUL V20.S4,V0.S4,V0.S4; \
 VFMUL V21.S4,V1.S4,V1.S4; \
 VFADD V0.S4,V18.S4,V18.S4; \
 VFADD V1.S4,V19.S4,V19.S4; \
 SUBS $1,R9; \
 BNE next; \
 VST1.P [V18.S4,V19.S4],32(R0); \
 SUBS $1,R5; \
 BNE strip; \
 RET

// The scale conversion can divide by 16 on exactly shifted dots.
// 0x4f3ce400 encodes SCVTF V0.4S,V0.4S,#4.
#define GROUP_FIXED_END \
 VLD1.P 32(R4),[V20.S4,V21.S4]; \
 WORD $0x4f3ce400; \
 WORD $0x4f3ce421; \
 APPLY_SCALES

#define GROUP_END \
 VLD1.P 32(R4),[V20.S4,V21.S4]; \
 VSCVTF V0.S4,V0.S4; \
 VSCVTF V1.S4,V1.S4; \
 APPLY_SCALES
