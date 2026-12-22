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
