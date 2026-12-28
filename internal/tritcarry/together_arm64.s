//go:build arm64 && !purego

#include "textflag.h"

#define FINISH B saveTogether
#include "fringe_arm64.h"

// A 16-byte right vector holds four consecutive rows of four columns.
// TBL transposes that tile. SDOT then takes four left coefficients
// from lane i and accumulates the four columns into one vector.
DATA transpose4<>+0(SB)/8, $0x0d0905010c080400
DATA transpose4<>+8(SB)/8, $0x0f0b07030e0a0602
GLOBL transpose4<>(SB),RODATA|NOPTR,$16

#define TRANS(i) WORD $(0x4e160000+((i)<<5)+(i))
#define TLOAD \
    VLD1.P 64(R2),[V28.B16,V29.B16,V30.B16,V31.B16]; \
    TRANS(28); TRANS(29); TRANS(30); TRANS(31)
#define INDEX(d,a,b,i) WORD $(0x4f80e000+((a)<<16)+((b)<<5)+(d)+(((i)&1)<<21)+(((i)>>1)<<11))
#define TMAC(d,x) INDEX(d,x,28,0); INDEX(d,x,29,1); INDEX(d,x,30,2); INDEX(d,x,31,3)
#define TSUM(a,b,c,d)

// The final group always uses the original V0,4,8,12,16,20 slots
// (also their successors for n=2). V24..27 belong to that group.
// Each preceding group has four full rows. Its code and temporary
// are V23,V21 for n=1 or 4 and V30,V31 for n=2.
#define PROJECT(src,s,dst) WORD $(0x4f002400+((16-(s))<<16)+((src)<<5)+(dst))
#define FULL(ptr,v,src,tmp,mac,a,b,c,d) \
    FMOVQ.P 16(ptr),v; \
    PROJECT(src,6,tmp); mac(a,tmp); PROJECT(src,4,tmp); mac(b,tmp); \
    PROJECT(src,2,tmp); mac(c,tmp); mac(d,src)
#define STEP1(ptr,a,b,c,d) FULL(ptr,F23,23,21,MAC1,a,b,c,d)
#define STEP2(ptr,a,b,c,d) FULL(ptr,F30,30,31,MAC2,a,b,c,d)
#define STEP4(ptr,a,b,c,d) FULL(ptr,F23,23,21,TMAC,a,b,c,d)

#define RIGHT1g0 LOAD1
#define RIGHT1g1 RIGHT1g0; STEP1(R6,1,5,9,13)
#define RIGHT1g2 RIGHT1g1; STEP1(R7,2,6,10,14)
#define RIGHT1g3 RIGHT1g2; STEP1(R8,3,7,11,15)
#define RIGHT1g4 RIGHT1g3; STEP1(R9,16,18,19,20)
#define RIGHT2g0 LOAD2
#define RIGHT2g1 RIGHT2g0; STEP2(R6,2,6,10,14)
#define RIGHT2g2 RIGHT2g1; STEP2(R7,16,18,20,22)
#define RIGHT4g0 TLOAD
#define RIGHT4g1 RIGHT4g0; STEP4(R6,1,5,9,13)
#define RIGHT4g2 RIGHT4g1; STEP4(R7,2,6,10,14)
#define RIGHT4g3 RIGHT4g2; STEP4(R8,3,7,11,15)
#define RIGHT4g4 RIGHT4g3; STEP4(R9,16,18,19,20)

TEXT ·togetherDot(SB),NOSPLIT,$0-48
    MOVD dst+0(FP),R0
    MOVD z+8(FP),R1
    MOVD b+16(FP),R2
    MOVD r+24(FP),R4
    MOVD k+32(FP),R3
    MOVD n+40(FP),R5
    MOVD R0,R11
    CMP $4,R5
    BEQ start4
    CMP $2,R5
    BEQ start2

start1:
    MOVD R1,R6
    ADD R3,R1
    ADD $16,R0
    VMOVI $0,V1.B16
    VMOVI $0,V5.B16
    VMOVI $0,V9.B16
    VMOVI $0,V13.B16
    CMP $5,R4
    BEQ dot1r5
    CMP $6,R4
    BEQ dot1r6
    CMP $7,R4
    BEQ dot1r7
    CMP $8,R4
    BEQ dot1r8
    MOVD R1,R7
    ADD R3,R1
    ADD $16,R0
    VMOVI $0,V2.B16
    VMOVI $0,V6.B16
    VMOVI $0,V10.B16
    VMOVI $0,V14.B16
    CMP $9,R4
    BEQ dot1r9
    CMP $10,R4
    BEQ dot1r10
    CMP $11,R4
    BEQ dot1r11
    CMP $12,R4
    BEQ dot1r12
    MOVD R1,R8
    ADD R3,R1
    ADD $16,R0
    VMOVI $0,V3.B16
    VMOVI $0,V7.B16
    VMOVI $0,V11.B16
    VMOVI $0,V15.B16
    CMP $13,R4
    BEQ dot1r13
    CMP $14,R4
    BEQ dot1r14
    CMP $15,R4
    BEQ dot1r15
    CMP $16,R4
    BEQ dot1r16
    MOVD R1,R9
    ADD R3,R1
    ADD $16,R0
    VMOVI $0,V16.B16
    VMOVI $0,V18.B16
    VMOVI $0,V19.B16
    VMOVI $0,V20.B16
    B dot1r17

start2:
    MOVD R1,R6
    ADD R3,R1
    ADD $32,R0
    VMOVI $0,V2.B16; VMOVI $0,V3.B16
    VMOVI $0,V6.B16; VMOVI $0,V7.B16
    VMOVI $0,V10.B16; VMOVI $0,V11.B16
    VMOVI $0,V14.B16; VMOVI $0,V15.B16
    CMP $5,R4
    BEQ dot2r5
    CMP $6,R4
    BEQ dot2r6
    CMP $7,R4
    BEQ dot2r7
    CMP $8,R4
    BEQ dot2r8
    MOVD R1,R7
    ADD R3,R1
    ADD $32,R0
    VMOVI $0,V16.B16; VMOVI $0,V17.B16
    VMOVI $0,V18.B16; VMOVI $0,V19.B16
    VMOVI $0,V20.B16; VMOVI $0,V21.B16
    VMOVI $0,V22.B16; VMOVI $0,V23.B16
    CMP $9,R4
    BEQ dot2r9
    CMP $10,R4
    BEQ dot2r10
    B dot2r12

start4:
    MOVD $transpose4<>(SB),R12
    VLD1 (R12),[V22.B16]
    CMP $1,R4
    BEQ dot4r1
    CMP $2,R4
    BEQ dot4r2
    CMP $3,R4
    BEQ dot4r3
    CMP $4,R4
    BEQ dot4r4
    MOVD R1,R6
    ADD R3,R1
    ADD $64,R0
    VMOVI $0,V1.B16
    VMOVI $0,V5.B16
    VMOVI $0,V9.B16
    VMOVI $0,V13.B16
    CMP $5,R4
    BEQ dot4r5
    CMP $6,R4
    BEQ dot4r6
    CMP $7,R4
    BEQ dot4r7
    CMP $8,R4
    BEQ dot4r8
    MOVD R1,R7
    ADD R3,R1
    ADD $64,R0
    VMOVI $0,V2.B16
    VMOVI $0,V6.B16
    VMOVI $0,V10.B16
    VMOVI $0,V14.B16
    CMP $9,R4
    BEQ dot4r9
    CMP $10,R4
    BEQ dot4r10
    CMP $11,R4
    BEQ dot4r11
    CMP $12,R4
    BEQ dot4r12
    MOVD R1,R8
    ADD R3,R1
    ADD $64,R0
    VMOVI $0,V3.B16
    VMOVI $0,V7.B16
    VMOVI $0,V11.B16
    VMOVI $0,V15.B16
    CMP $13,R4
    BEQ dot4r13
    CMP $14,R4
    BEQ dot4r14
    CMP $15,R4
    BEQ dot4r15
    CMP $16,R4
    BEQ dot4r16
    MOVD R1,R9
    ADD R3,R1
    ADD $64,R0
    VMOVI $0,V16.B16
    VMOVI $0,V18.B16
    VMOVI $0,V19.B16
    VMOVI $0,V20.B16
    B dot4r17

dot1r5:
    ONE(inner1r5,ZERO1,RIGHT1g1,MAC1,SUM1,SAVE1)
dot1r6:
    TWO(inner1r6,ZERO1,RIGHT1g1,MAC1,SUM1,SAVE1)
dot1r7:
    THREE(inner1r7,ZERO1,RIGHT1g1,MAC1,SUM1,SAVE1)
dot1r8:
    BLOCK4(inner1r8,ZERO1,RIGHT1g1,MAC1,SUM1,SAVE1)
dot1r9:
    ONE(inner1r9,ZERO1,RIGHT1g2,MAC1,SUM1,SAVE1)
dot1r10:
    TWO(inner1r10,ZERO1,RIGHT1g2,MAC1,SUM1,SAVE1)
dot1r11:
    THREE(inner1r11,ZERO1,RIGHT1g2,MAC1,SUM1,SAVE1)
dot1r12:
    BLOCK4(inner1r12,ZERO1,RIGHT1g2,MAC1,SUM1,SAVE1)
dot1r13:
    ONE(inner1r13,ZERO1,RIGHT1g3,MAC1,SUM1,SAVE1)
dot1r14:
    TWO(inner1r14,ZERO1,RIGHT1g3,MAC1,SUM1,SAVE1)
dot1r15:
    THREE(inner1r15,ZERO1,RIGHT1g3,MAC1,SUM1,SAVE1)
dot1r16:
    BLOCK4(inner1r16,ZERO1,RIGHT1g3,MAC1,SUM1,SAVE1)
dot1r17:
    ONE(inner1r17,ZERO1,RIGHT1g4,MAC1,SUM1,SAVE1)
dot2r5:
    ONE(inner2r5,ZERO2,RIGHT2g1,MAC2,SUM2,SAVE2)
dot2r6:
    TWO(inner2r6,ZERO2,RIGHT2g1,MAC2,SUM2,SAVE2)
dot2r7:
    THREE(inner2r7,ZERO2,RIGHT2g1,MAC2,SUM2,SAVE2)
dot2r8:
    BLOCK4(inner2r8,ZERO2,RIGHT2g1,MAC2,SUM2,SAVE2)
dot2r9:
    ONE(inner2r9,ZERO2,RIGHT2g2,MAC2,SUM2,SAVE2)
dot2r10:
    TWO(inner2r10,ZERO2,RIGHT2g2,MAC2,SUM2,SAVE2)
dot2r12:
    BLOCK4(inner2r12,ZERO2,RIGHT2g2,MAC2,SUM2,SAVE2)
dot4r1:
    ONE(inner4r1,ZERO1,RIGHT4g0,TMAC,TSUM,SAVE4)
dot4r2:
    TWO(inner4r2,ZERO1,RIGHT4g0,TMAC,TSUM,SAVE4)
dot4r3:
    THREE(inner4r3,ZERO1,RIGHT4g0,TMAC,TSUM,SAVE4)
dot4r4:
    BLOCK4(inner4r4,ZERO1,RIGHT4g0,TMAC,TSUM,SAVE4)
dot4r5:
    ONE(inner4r5,ZERO1,RIGHT4g1,TMAC,TSUM,SAVE4)
dot4r6:
    TWO(inner4r6,ZERO1,RIGHT4g1,TMAC,TSUM,SAVE4)
dot4r7:
    THREE(inner4r7,ZERO1,RIGHT4g1,TMAC,TSUM,SAVE4)
dot4r8:
    BLOCK4(inner4r8,ZERO1,RIGHT4g1,TMAC,TSUM,SAVE4)
dot4r9:
    ONE(inner4r9,ZERO1,RIGHT4g2,TMAC,TSUM,SAVE4)
dot4r10:
    TWO(inner4r10,ZERO1,RIGHT4g2,TMAC,TSUM,SAVE4)
dot4r11:
    THREE(inner4r11,ZERO1,RIGHT4g2,TMAC,TSUM,SAVE4)
dot4r12:
    BLOCK4(inner4r12,ZERO1,RIGHT4g2,TMAC,TSUM,SAVE4)
dot4r13:
    ONE(inner4r13,ZERO1,RIGHT4g3,TMAC,TSUM,SAVE4)
dot4r14:
    TWO(inner4r14,ZERO1,RIGHT4g3,TMAC,TSUM,SAVE4)
dot4r15:
    THREE(inner4r15,ZERO1,RIGHT4g3,TMAC,TSUM,SAVE4)
dot4r16:
    BLOCK4(inner4r16,ZERO1,RIGHT4g3,TMAC,TSUM,SAVE4)
dot4r17:
    ONE(inner4r17,ZERO1,RIGHT4g4,TMAC,TSUM,SAVE4)

// The final group has already been saved. Now emit its predecessors.
saveTogether:
    MOVD R11,R0
    CMP $4,R5
    BEQ save4
    CMP $2,R5
    BEQ save2
save1:
    SUM1(V1,V2,V0,V0)
    SUM1(V5,V6,V0,V0)
    SUM1(V9,V10,V0,V0)
    SUM1(V13,V14,V0,V0)
    SUB4(V13,V9)
    SUB4(V9,V5)
    SUB4(V5,V1)
    SAVE1(V1); SAVE1(V5); SAVE1(V9); SAVE1(V13)
    CMP $8,R4
    BLE doneTogether
    SUM1(V2,V3,V0,V0)
    SUM1(V6,V7,V0,V0)
    SUM1(V10,V11,V0,V0)
    SUM1(V14,V15,V0,V0)
    SUB4(V14,V10)
    SUB4(V10,V6)
    SUB4(V6,V2)
    SAVE1(V2); SAVE1(V6); SAVE1(V10); SAVE1(V14)
    CMP $12,R4
    BLE doneTogether
    SUM1(V3,V4,V0,V0)
    SUM1(V7,V8,V0,V0)
    SUM1(V11,V12,V0,V0)
    SUM1(V15,V16,V0,V0)
    SUB4(V15,V11)
    SUB4(V11,V7)
    SUB4(V7,V3)
    SAVE1(V3); SAVE1(V7); SAVE1(V11); SAVE1(V15)
    CMP $16,R4
    BLE doneTogether
    SUM1(V16,V17,V0,V0)
    SUM1(V18,V19,V0,V0)
    SUM1(V19,V20,V0,V0)
    SUM1(V20,V21,V0,V0)
    SUB4(V20,V19)
    SUB4(V19,V18)
    SUB4(V18,V16)
    SAVE1(V16); SAVE1(V18); SAVE1(V19); SAVE1(V20)
    RET
save2:
    SUM2(V2,V3,V0,V0)
    SUM2(V6,V7,V0,V0)
    SUM2(V10,V11,V0,V0)
    SUM2(V14,V15,V0,V0)
    SUB4(V14,V10)
    SUB4(V10,V6)
    SUB4(V6,V2)
    SAVE2(V2); SAVE2(V6); SAVE2(V10); SAVE2(V14)
    CMP $8,R4
    BLE doneTogether
    SUM2(V16,V17,V0,V0)
    SUM2(V18,V19,V0,V0)
    SUM2(V20,V21,V0,V0)
    SUM2(V22,V23,V0,V0)
    SUB4(V22,V20)
    SUB4(V20,V18)
    SUB4(V18,V16)
    SAVE2(V16); SAVE2(V18); SAVE2(V20); SAVE2(V22)
    RET
save4:
    CMP $4,R4
    BLE doneTogether
    SUB4(V13,V9)
    SUB4(V9,V5)
    SUB4(V5,V1)
    SAVE4(V1); SAVE4(V5); SAVE4(V9); SAVE4(V13)
    CMP $8,R4
    BLE doneTogether
    SUB4(V14,V10)
    SUB4(V10,V6)
    SUB4(V6,V2)
    SAVE4(V2); SAVE4(V6); SAVE4(V10); SAVE4(V14)
    CMP $12,R4
    BLE doneTogether
    SUB4(V15,V11)
    SUB4(V11,V7)
    SUB4(V7,V3)
    SAVE4(V3); SAVE4(V7); SAVE4(V11); SAVE4(V15)
    CMP $16,R4
    BLE doneTogether
    SUB4(V20,V19)
    SUB4(V19,V18)
    SUB4(V18,V16)
    SAVE4(V16); SAVE4(V18); SAVE4(V19); SAVE4(V20)
doneTogether:
    RET
