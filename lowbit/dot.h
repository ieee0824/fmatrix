// AdvSIMD SDOT vd.4s, vn.16b, vm.16b. The Go assembler currently
// lacks this mnemonic. The Go entry points check HasASIMDDP.
#define DOT(d,n,m) WORD $(0x4e809400 | ((m)<<16) | ((n)<<5) | (d))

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

// Rounding gives (p+8)>>4 with no byte overflow, for p=16*h+l.
#define BALANCED4 \
 VSRSHR $4,V8.B16,V12.B16 ; \
 VSRSHR $4,V9.B16,V13.B16 ; \
 VSRSHR $4,V10.B16,V14.B16 ; \
 VSRSHR $4,V11.B16,V15.B16 ; \
 DOT(4,8,16) ; \
 DOT(5,9,16) ; \
 DOT(6,10,16) ; \
 DOT(7,11,16) ; \
 DOT(0,12,16) ; \
 DOT(1,13,16) ; \
 DOT(2,14,16) ; \
 DOT(3,15,16)

#define BALANCED_END \
 REDUCE ; \
 VSHL $4,V0.S4,V2.S4 ; \
 VSUB V2.S4,V1.S4,V1.S4
