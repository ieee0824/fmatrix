// Low three fields are (x+1)*4^q, top field is signed x*64.
// Maintain their partial sums with the original scales. SSRA #2 merges
// consecutive levels exactly, only once after the complete K reduction.
#define IDX(d,n,m,j) WORD $(0x4f80e000+((m)<<16)+((n)<<5)+(d)+(((j)&1)<<21)+(((j)>>1)<<11))
#define DOT(d,n,m) WORD $(0x4e809400+((m)<<16)+((n)<<5)+(d))
#define FOLD(d,n) WORD $(0x4f3e1400+((n)<<5)+(d))
#define FINISH(d) FOLD((d)+2,(d)+3); FOLD((d)+1,(d)+2); FOLD(d,(d)+1)
#define MASK(v) \
	VAND V24.B16,v.B16,V29.B16; VAND V25.B16,v.B16,V30.B16; \
	VAND V26.B16,v.B16,V31.B16; VAND V27.B16,v.B16,v.B16
#ifdef BROADCAST
#define PAIR(x,y,b,m,i,d) \
	VDUP b.S[i],V31.S4; VAND m.B16,x.B16,V29.B16; VAND m.B16,y.B16,V30.B16; \
	DOT(d,29,31); DOT((d)+4,30,31)
#define ROW(x,b,m,i,d) VDUP b.S[i],V31.S4; VAND m.B16,x.B16,V29.B16; DOT(d,29,31)
#define ONE(x,a,b,c,d,i) \
	ROW(x,a,V24,i,0); ROW(x,b,V25,i,1); ROW(x,c,V26,i,2); ROW(x,d,V27,i,3)
#define TWO(x,y,a,b,c,d,i) \
	PAIR(x,y,a,V24,i,0); PAIR(x,y,b,V25,i,1); PAIR(x,y,c,V26,i,2); PAIR(x,y,d,V27,i,3)
#define B_GROUP(a,b,c,d) \
	ONE(V8,a,b,c,d,0); ONE(V9,a,b,c,d,1); ONE(V10,a,b,c,d,2); ONE(V11,a,b,c,d,3)
#define B_DOUBLE(a,b,c,d) \
	TWO(V8,V12,a,b,c,d,0); TWO(V9,V13,a,b,c,d,1); TWO(V10,V14,a,b,c,d,2); TWO(V11,V15,a,b,c,d,3)
#define GL B_GROUP(V16,V18,V20,V22)
#define GH B_GROUP(V17,V19,V21,V23)
#define DL B_DOUBLE(V16,V18,V20,V22)
#define DH B_DOUBLE(V17,V19,V21,V23)
#else
#define STEP(v,id,d,m,j) \
	MASK(v); IDX(d,29,m,j); IDX((d)+1,30,(m)+2,j); IDX((d)+2,31,(m)+4,j); IDX((d)+3,id,(m)+6,j)
#define GROUP(m) \
	STEP(V8,8,0,m,0); STEP(V9,9,0,m,1); STEP(V10,10,0,m,2); STEP(V11,11,0,m,3)
#define DOUBLE(m) \
	STEP(V8,8,0,m,0); STEP(V12,12,4,m,0); STEP(V9,9,0,m,1); STEP(V13,13,4,m,1); \
	STEP(V10,10,0,m,2); STEP(V14,14,4,m,2); STEP(V11,11,0,m,3); STEP(V15,15,4,m,3)
#define GL GROUP(16)
#define GH GROUP(17)
#define DL DOUBLE(16)
#define DH DOUBLE(17)
#endif
#define INITIAL \
	VMOV V28.B16,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16; VMOVI $0,V3.B16
#define LEFT VLD1.P 64(R1),[V8.B16,V9.B16,V10.B16,V11.B16]
#define OTHER VLD1.P 64(R4),[V12.B16,V13.B16,V14.B16,V15.B16]

#ifdef BROADCAST
TEXT ·dotDup(SB),NOSPLIT,$0-32
#else
TEXT ·dotLane(SB),NOSPLIT,$0-32
#endif
	MOVD dst+0(FP),R0
	MOVD a+8(FP),R1
	MOVD b+16(FP),R2
	MOVD m+24(FP),R3
	VLD1.P 64(R2),[V16.B16,V17.B16,V18.B16,V19.B16]
	VLD1 (R2),[V20.B16,V21.B16,V22.B16,V23.B16]
	VMOVI $0,V28.B16
	VMOVI $255,V29.B16
	DOT(28,16,29)
	DOT(28,17,29)
	DOT(28,18,29)
	DOT(28,19,29)
	DOT(28,20,29)
	DOT(28,21,29)
	VMOVI $3,V24.B16
	VMOVI $12,V25.B16
	VMOVI $48,V26.B16
	VMOVI $192,V27.B16
	VADDV V28.S4,V28
	VDUP V28.S[0],V28.S4
	ADD $128,R1,R4
next:
	CMP $8,R3
	BLO tail
	LEFT
	OTHER
	INITIAL
	VMOV V28.B16,V4.B16
	VMOVI $0,V5.B16
	VMOVI $0,V6.B16
	VMOVI $0,V7.B16
	DL
	LEFT
	OTHER
	DH
	FINISH(0)
	FINISH(4)
	FSTPQ (F0,F4),(R0)
	ADD $32,R0
	ADD $128,R1
	ADD $128,R4
	SUB $8,R3
	B next
tail:
	TBZ $2,R3,pair
	LEFT
	INITIAL
	GL
	LEFT
	GH
	FINISH(0)
	FMOVQ.P F0,16(R0)
pair:
	TBZ $1,R3,single
	FLDPD 0(R1),(F8,F9)
	FLDPD 16(R1),(F10,F11)
	INITIAL
	GL
	FLDPD 32(R1),(F8,F9)
	FLDPD 48(R1),(F10,F11)
	GH
	FINISH(0)
	FMOVD.P F0,8(R0)
	ADD $64,R1
single:
	TBZ $0,R3,done
	FLDPQ (R1),(F8,F9)
	VMOVI $0,V0.B16
	VMOVI $0,V1.B16
	VMOVI $0,V2.B16
	VMOVI $0,V3.B16
	MASK(V8)
	DOT(0,29,16)
	DOT(1,30,18)
	DOT(2,31,20)
	DOT(3,8,22)
	MASK(V9)
	DOT(0,29,17)
	DOT(1,30,19)
	DOT(2,31,21)
	DOT(3,9,23)
	FINISH(0)
	VADDV V0.S4,V0
	VADD V28.S4,V0.S4,V0.S4
	FMOVS F0,(R0)
done:
	RET
