//go:build arm64 && !purego

#include "textflag.h"

// V0..14 = [P,B,C,T,A] for up to three independent ten-row blocks.
// V15..18 hold P. V19,V20 form two T -> C -> B chains and V21 holds A.
// V22,V23 = -3,-28. V24..27 hold the optional lookup, V28..31 the right.
#define START \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD b+16(FP),R2; \
	MOVD triples+24(FP),R3; MOVD singles+32(FP),R4; MOVD k+40(FP),R5; \
	VMOVI $253,V22.B16; VMOVI $228,V23.B16
#define LOADTABLE \
	MOVD lookup+48(FP),R10; VLD1 (R10),[V24.B16,V25.B16,V26.B16,V27.B16]
#define ZERO5(p,b,c,t,a) \
	VMOVI $0,p.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,t.B16; VMOVI $0,a.B16
#define RESET MOVD R2,R6; MOVD R5,R7; ZERO5(V0,V1,V2,V3,V4)
#define RESET3 \
	ADD R5<<1,R1,R8; ADD R5<<2,R1,R9; RESET; \
	ZERO5(V5,V6,V7,V8,V9); ZERO5(V10,V11,V12,V13,V14)
#define DOT(d,q,b) WORD $(0x4e809400+((b)<<16)+((q)<<5)+(d))
#define MM(d,q,b) WORD $(0x4e80a400+((b)<<16)+((q)<<5)+(d))
#define RIGHT1 VLD4R.P 32(R6),[V28.D2,V29.D2,V30.D2,V31.D2]
#define RIGHT2 \
	VLD2.P 32(R6),[V15.B16,V16.B16]; VLD2.P 32(R6),[V17.B16,V18.B16]; \
	VZIP1 V16.D2,V15.D2,V28.D2; VZIP2 V16.D2,V15.D2,V29.D2; \
	VZIP1 V18.D2,V17.D2,V30.D2; VZIP2 V18.D2,V17.D2,V31.D2

// URSHR .16B,#2. An index of 64 selects zero, which is correct for -1,-2.
#define LBEGIN(x,y,i,j) \
	WORD $(0x6f0e2400+((i)<<5)+19); WORD $(0x6f0e2400+((j)<<5)+20)
#define LEND \
	VTBL V19.B16,[V24.B16,V25.B16,V26.B16,V27.B16],V19.B16; \
	VTBL V20.B16,[V24.B16,V25.B16,V26.B16,V27.B16],V20.B16
// Round the first and last right shifts, but not the SSRA .16B,#3.
#define SBEGIN(x,y,i,j) \
	VSRSHR $2,x.B16,V19.B16; VSRSHR $2,y.B16,V20.B16; \
	WORD $0x4f0d1673; WORD $0x4f0d1694
#define SEND \
	VSRSHR $3,V19.B16,V19.B16; VSRSHR $3,V20.B16,V20.B16; \
	VSHL $4,V19.B16,V19.B16; VSHL $4,V20.B16,V20.B16

// Consume each projection before destructively advancing its register.
// P=a-3b+9c+28d+84e. A=-3P, T=16(d+3e), C=T-28P, B=-3C mod 256.
#define PAIR(op,d,x,y,i,j,u,v,begin,end) \
	begin(x,y,i,j); \
	VMUL V22.B16,x.B16,V21.B16; op(d,i,u); op(d+4,21,u); \
	end; \
	VMUL V22.B16,y.B16,V21.B16; op(d,j,v); op(d+4,21,v); \
	op(d+3,19,u); VMLA V23.B16,x.B16,V19.B16; \
	op(d+3,20,v); VMLA V23.B16,y.B16,V20.B16; \
	op(d+2,19,u); VMUL V22.B16,V19.B16,V19.B16; \
	op(d+2,20,v); VMUL V22.B16,V20.B16,V20.B16; \
	op(d+1,19,u); op(d+1,20,v)
#define BLOCK(op,d,r,begin,end) \
	VLD1.P 64(r),[V15.B16,V16.B16,V17.B16,V18.B16]; \
	PAIR(op,d,V15,V16,15,16,28,29,begin,end); \
	PAIR(op,d,V17,V18,17,18,30,31,begin,end)

// MOVI V15.4S,#3 and MOVI V16.4S,#7. Keep one copy of Z to break
// the destructive update cycle Z <- Z+3B, B <- B+3C, C <- C+7Z.
#define FACTORS WORD $0x4f00046f; WORD $0x4f0004f0
#define RECOVER(p,b,c,t,a) \
	VMLA V15.S4,p.S4,a.S4; VSHL $2,p.S4,p.S4; \
	VMLS V16.S4,t.S4,p.S4; VSSHR $4,t.S4,t.S4; \
	VSSHR $8,a.S4,a.S4; VMOV p.B16,V17.B16; \
	VMLA V15.S4,b.S4,p.S4; VMLA V15.S4,c.S4,b.S4; \
	VMLA V16.S4,V17.S4,c.S4; VMLS V15.S4,a.S4,t.S4; \
	VSSHR $8,p.S4,p.S4; VSSHR $8,b.S4,b.S4; VSSHR $8,c.S4,c.S4
#define COMBINE(p,b,c,t,a,i,j,l,h,f) \
	VADDP i.S4,p.S4,p.S4; VADDP j.S4,b.S4,b.S4; \
	VADDP l.S4,c.S4,c.S4; VADDP h.S4,t.S4,t.S4; VADDP f.S4,a.S4,a.S4; \
	RECOVER(p,b,c,t,a)
// ST4 {V[d].D,...,V[d+3].D}[lane],[R0],#32, followed by two rows.
#define LO(d,a) WORD $(0x0dbfa400+(d)); VST1.P a.D[0],8(R0)
#define HI(d,a) WORD $(0x4dbfa400+(d)); VST1.P a.D[1],8(R0)
#define OUT1X \
	COMBINE(V0,V1,V2,V3,V4,V0,V1,V2,V3,V4); LO(0,V4)
#define OUT1Y \
	COMBINE(V0,V1,V2,V3,V4,V5,V6,V7,V8,V9); LO(0,V4); HI(0,V4); \
	COMBINE(V10,V11,V12,V13,V14,V10,V11,V12,V13,V14); LO(10,V14)
#define STORE(p,b,c,t,a) \
	RECOVER(p,b,c,t,a); VST1.P [p.S4,b.S4,c.S4,t.S4],64(R0); VST1.P [a.S4],16(R0)
#define OUT2X STORE(V0,V1,V2,V3,V4)
#define OUT2Y OUT2X; STORE(V5,V6,V7,V8,V9); STORE(V10,V11,V12,V13,V14)

#define READER(op,begin,end,right,outx,outy) \
	CBZ R3,tail; \
rows30: RESET3; \
inner30: right; \
	BLOCK(op,0,R1,begin,end); BLOCK(op,5,R8,begin,end); BLOCK(op,10,R9,begin,end); \
	SUBS $32,R7; BNE inner30; \
	FACTORS; outy; MOVD R9,R1; SUBS $1,R3; BNE rows30; \
tail: CBZ R4,done; \
rows10: RESET; \
inner10: right; BLOCK(op,0,R1,begin,end); \
	SUBS $32,R7; BNE inner10; \
	FACTORS; outx; SUBS $1,R4; BNE rows10; \
done: RET

TEXT ·lookup28Dot(SB),NOSPLIT,$0-56
	START
	LOADTABLE
	READER(DOT,LBEGIN,LEND,RIGHT1,OUT1X,OUT1Y)

TEXT ·lookup28MM(SB),NOSPLIT,$0-56
	START
	LOADTABLE
	READER(MM,LBEGIN,LEND,RIGHT2,OUT2X,OUT2Y)

TEXT ·shift28Dot(SB),NOSPLIT,$0-48
	START
	READER(DOT,SBEGIN,SEND,RIGHT1,OUT1X,OUT1Y)

TEXT ·shift28MM(SB),NOSPLIT,$0-48
	START
	READER(MM,SBEGIN,SEND,RIGHT2,OUT2X,OUT2Y)
