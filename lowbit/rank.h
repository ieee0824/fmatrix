// Escapes have mask byte 255. Count them independently of the rank
// computation so the next literal load need not wait on the scan.
// V27 contains 128. The lookup in VTBX keeps the dictionary value
// on non-escapes and overwrites escapes with literal rank - 1.
#define RANK_HEAD \
 VLD1 (R3),[V21.B16]; \
 VCMEQ $0,V16.B16,V18.B16; \
 VADDV V18.B16,V23; \
 VMOV V23.B[0],R6; \
 VORR V27.B16,V18.B16,V22.B16; \
 MOVB R6,R6; \
 SUB R6,R3,R3

// Four shift-add stages, with negative inclusive counts.
#define RANK_EARLY \
 RANK_HEAD; \
 VEXT $15,V18.B16,V30.B16,V19.B16; \
 VADD V18.B16,V19.B16,V20.B16; \
 VEXT $14,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VEXT $12,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VEXT $8,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VSUB V20.B16,V22.B16,V22.B16; \
 VTBX V22.B16,[V21.B16],V17.B16

// 255 * 0xfbfcfdff = 0x01010101 (mod 2^32) gives four independent
// scans in one multiply. Broadcast the preceding group's end, then
// the end from two groups back, to get positive inclusive counts.
#define RANK_WORD \
 RANK_HEAD; \
 VMUL V24.S4,V18.S4,V20.S4; \
 VTBL V25.B16,[V20.B16],V19.B16; \
 VADD V19.B16,V20.B16,V20.B16; \
 VTBL V26.B16,[V20.B16],V19.B16; \
 VADD V19.B16,V20.B16,V20.B16; \
 VADD V20.B16,V22.B16,V22.B16; \
 VTBX V22.B16,[V21.B16],V17.B16
