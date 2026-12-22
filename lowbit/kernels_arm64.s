//go:build !purego

#include "textflag.h"

#include "dot.h"

TEXT ·sum16(SB), NOSPLIT, $0-20
 MOVD data+0(FP),R0
 MOVD blocks+8(FP),R1
 MOVD $1,R2
 VDUP R2,V2.B16
 VEOR V0.B16,V0.B16,V0.B16
sum:
 VLD1.P 16(R0),[V1.B16]
 DOT(0,1,2)
 SUBS $1,R1
 BNE sum
 VADDV V0.S4,V0
 VMOV V0.S[0],R2
 MOVW R2,ret+16(FP)
 RET

#define ACC4 \
 VSSHR $4,V8.B16,V12.B16 ; \
 VSSHR $4,V9.B16,V13.B16 ; \
 VSSHR $4,V10.B16,V14.B16 ; \
 VSSHR $4,V11.B16,V15.B16 ; \
 DOT(4,8,16) ; \
 DOT(5,9,16) ; \
 DOT(6,10,16) ; \
 DOT(7,11,16) ; \
 DOT(0,12,16) ; \
 DOT(1,13,16) ; \
 DOT(2,14,16) ; \
 DOT(3,15,16)

#define ACC8 \
 DOT(0,8,16) ; \
 DOT(1,9,16) ; \
 DOT(2,10,16) ; \
 DOT(3,11,16) ; \
 DOT(4,12,16) ; \
 DOT(5,13,16) ; \
 DOT(6,14,16) ; \
 DOT(7,15,16)

#define FINISH4 \
 REDUCE ; \
 VSHL $4,V0.S4,V2.S4 ; \
 VSUB V17.S4,V1.S4,V1.S4 ; \
 VSUB V2.S4,V1.S4,V1.S4

// One signed prefix and the unchanged packed byte per row pair.
TEXT ·dot4(SB), NOSPLIT, $0-52
 MOVD dst+0(FP),R0
 MOVD data+8(FP),R1
 MOVD x+16(FP),R2
 MOVD strips+24(FP),R3
 MOVD blocks+32(FP),R4
 MOVD step+40(FP),R5
 MOVWU correction+48(FP),R8
 VDUP R8,V17.S4
row:
 STRIP
loop:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VLD1.P 16(R6),[V16.B16]
 ACC4
 SUBS $1,R7
 BNE loop
 FINISH4
 STORE

// Matched full-byte control and ordinary signed eight-bit product.
TEXT ·dot8(SB), NOSPLIT, $0-48
 MOVD dst+0(FP),R0
 MOVD data+8(FP),R1
 MOVD x+16(FP),R2
 MOVD strips+24(FP),R3
 MOVD blocks+32(FP),R4
 MOVD step+40(FP),R5
row:
 STRIP
loop:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VLD1.P 16(R6),[V16.B16]
 VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]
 ACC8
 SUBS $1,R7
 BNE loop
 REDUCE
 STORE

// The final 1..15 bytes are copied once by Go and held in V18.
// The full x blocks are still streamed directly without padding.
TEXT ·dot4tail(SB), NOSPLIT, $0-52
 MOVD dst+0(FP),R0
 MOVD data+8(FP),R1
 MOVD x+16(FP),R2
 MOVD strips+24(FP),R3
 MOVD blocks+32(FP),R4
 MOVD tail+40(FP),R9
 MOVWU correction+48(FP),R8
 MOVD $4,R5
 VDUP R8,V17.S4
 VLD1 (R9),[V18.B16]
row:
 STRIP
 CBZ R7,end
loop:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VLD1.P 16(R6),[V16.B16]
 ACC4
 SUBS $1,R7
 BNE loop
end:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VMOV V18.B16,V16.B16
 ACC4
 FINISH4
 STORE

TEXT ·dot8tail(SB), NOSPLIT, $0-48
 MOVD dst+0(FP),R0
 MOVD data+8(FP),R1
 MOVD x+16(FP),R2
 MOVD strips+24(FP),R3
 MOVD blocks+32(FP),R4
 MOVD tail+40(FP),R9
 MOVD $4,R5
 VLD1 (R9),[V18.B16]
row:
 STRIP
 CBZ R7,end
loop:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VLD1.P 16(R6),[V16.B16]
 VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]
 ACC8
 SUBS $1,R7
 BNE loop
end:
 VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
 VMOV V18.B16,V16.B16
 VLD1.P 64(R1),[V12.B16,V13.B16,V14.B16,V15.B16]
 ACC8
 REDUCE
 STORE
