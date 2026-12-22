//go:build !purego

#include "textflag.h"

// AdvSIMD SDOT vd.4s, vn.16b, vm.16b. The Go assembler currently
// lacks this mnemonic. The Go entry points check HasASIMDDP.
#define DOT(d,n,m) WORD $(0x4e809400 | ((m)<<16) | ((n)<<5) | (d))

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

#define STRIP \
 MOVD R2,R6; \
 MOVD R4,R7; \
 VEOR V0.B16,V0.B16,V0.B16; \
 VEOR V1.B16,V1.B16,V1.B16; \
 VEOR V2.B16,V2.B16,V2.B16; \
 VEOR V3.B16,V3.B16,V3.B16; \
 VEOR V4.B16,V4.B16,V4.B16; \
 VEOR V5.B16,V5.B16,V5.B16; \
 VEOR V6.B16,V6.B16,V6.B16; \
 VEOR V7.B16,V7.B16,V7.B16

#define REDUCE \
 VADDP V1.S4,V0.S4,V0.S4; \
 VADDP V3.S4,V2.S4,V2.S4; \
 VADDP V5.S4,V4.S4,V4.S4; \
 VADDP V7.S4,V6.S4,V6.S4; \
 VADDP V2.S4,V0.S4,V0.S4; \
 VADDP V6.S4,V4.S4,V1.S4

#define STORE \
 CMP $4,R5; \
 BNE spread; \
 VST1.P [V0.S4,V1.S4],32(R0); \
 B next; \
spread: \
 VST1.P V0.S[0],(R0)(R5); \
 VST1.P V0.S[1],(R0)(R5); \
 VST1.P V0.S[2],(R0)(R5); \
 VST1.P V0.S[3],(R0)(R5); \
 VST1.P V1.S[0],(R0)(R5); \
 VST1.P V1.S[1],(R0)(R5); \
 VST1.P V1.S[2],(R0)(R5); \
 VST1.P V1.S[3],(R0)(R5); \
next: \
 SUBS $1,R3; \
 BNE row; \
 RET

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
 VSSHR $4,V8.B16,V12.B16
 VSSHR $4,V9.B16,V13.B16
 VSSHR $4,V10.B16,V14.B16
 VSSHR $4,V11.B16,V15.B16
 DOT(4,8,16)
 DOT(5,9,16)
 DOT(6,10,16)
 DOT(7,11,16)
 DOT(0,12,16)
 DOT(1,13,16)
 DOT(2,14,16)
 DOT(3,15,16)
 SUBS $1,R7
 BNE loop
 REDUCE
 VSHL $4,V0.S4,V2.S4
 VSUB V17.S4,V1.S4,V1.S4
 VSUB V2.S4,V1.S4,V1.S4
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
 DOT(0,8,16)
 DOT(1,9,16)
 DOT(2,10,16)
 DOT(3,11,16)
 DOT(4,12,16)
 DOT(5,13,16)
 DOT(6,14,16)
 DOT(7,15,16)
 SUBS $1,R7
 BNE loop
 REDUCE
 STORE
