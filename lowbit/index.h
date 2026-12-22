// V16 holds byte indices. V17 is the result of the direct lookup.
// An empty slot at index zero is filled from the next 16 literals.
// V18 is -1 on escapes. V20 becomes the negative inclusive rank.
// V18 - V20 then gives the zero-based literal index on those lanes.
// V30 is zero. The signed last rank advances R3 without a branch.
#define FILL \
 VLD1 (R3),[V21.B16]; \
 VCMEQ $0,V16.B16,V18.B16; \
 VEXT $15,V18.B16,V30.B16,V19.B16; \
 VADD V18.B16,V19.B16,V20.B16; \
 VEXT $14,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VEXT $12,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VEXT $8,V20.B16,V30.B16,V19.B16; \
 VADD V20.B16,V19.B16,V20.B16; \
 VMOV V20.B[15],R6; \
 VSUB V20.B16,V18.B16,V22.B16; \
 MOVB R6,R6; \
 VTBL V22.B16,[V21.B16],V23.B16; \
 SUB R6,R3,R3; \
 VAND V23.B16,V18.B16,V23.B16; \
 VORR V23.B16,V17.B16,V17.B16
