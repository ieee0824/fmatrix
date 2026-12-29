// Common ten-row and forty-row loops for five projections.
// STREAM_ONE, STREAM_TWO, START, BLOCK, THREE and RECOVER are provided by the codec.
#define ZERO5(a,b,c,d,e) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; \
	VMOVI $0,d.B16; VMOVI $0,e.B16
#define FIRST MOVD R2,R5; MOVD R4,R6; ZERO5(V0,V1,V2,V3,V4)
#define FOUR \
	FIRST; ADD R4<<1,R1,R8; ADD R4<<2,R1,R9; ADD R4<<1,R9,R10; \
	ZERO5(V5,V6,V7,V8,V9); ZERO5(V10,V11,V12,V13,V14); ZERO5(V15,V16,V17,V18,V19)
#define DOT(d,q,b) WORD $(0x4e809400+((b)<<16)+((q)<<5)+(d))
#define MM(d,q,b) WORD $(0x4e80a400+((b)<<16)+((q)<<5)+(d))
#define RIGHT1 VLD4R.P 32(R5),[V28.D2,V29.D2,V30.D2,V31.D2]
#define ZIP(x,y) \
	VLD2.P 32(R5),[V24.B16,V25.B16]; \
	VZIP1 V25.D2,V24.D2,x.D2; VZIP2 V25.D2,V24.D2,y.D2
#define RIGHT2 ZIP(V28,V29); ZIP(V30,V31)

#define ALL(op) BLOCK(op,0,R1); BLOCK(op,5,R8); BLOCK(op,10,R9); BLOCK(op,15,R10)

// SDOT yields two partial sums for each row. Combine two blocks into
// [even A, odd A, even B, odd B] before the five-projection recovery.
#define PAIR(p,b,c,d,a,x,y,z,w,v) \
	VADDP x.S4,p.S4,p.S4; VADDP y.S4,b.S4,b.S4; \
	VADDP z.S4,c.S4,c.S4; VADDP w.S4,d.S4,d.S4; VADDP v.S4,a.S4,a.S4; \
	RECOVER(p,b,c,d,a)
// ST4 {V[d].D,...,V[d+3].D}[lane], [R0], #32, then a fifth pair.
#define OUTLO(d,v) WORD $(0x0dbfa400+(d)); VST1.P v.D[0],8(R0)
#define OUTHI(d,v) WORD $(0x4dbfa400+(d)); VST1.P v.D[1],8(R0)
#define OUT2(p,b,c,d,a) \
	RECOVER(p,b,c,d,a); VST1.P [p.S4,b.S4,c.S4,d.S4],64(R0); VST1.P [a.S4],16(R0)

TEXT STREAM_ONE(SB),NOSPLIT,$0-48
	START
	CMP $40,R7
	BLO ten1
	CMP $40,R3
	BLO ten1
forty1:
	FOUR
inner1:
	RIGHT1
	ALL(DOT)
	SUBS $32,R6
	BNE inner1
	THREE
	PAIR(V0,V1,V2,V3,V4,V5,V6,V7,V8,V9)
	OUTLO(0,V4)
	OUTHI(0,V4)
	PAIR(V10,V11,V12,V13,V14,V15,V16,V17,V18,V19)
	OUTLO(10,V14)
	OUTHI(10,V14)
	MOVD R10,R1
	SUB $40,R3
	CMP $40,R3
	BHS forty1
	CBZ R3,done1
ten1:
	FIRST
short1:
	RIGHT1
	BLOCK(DOT,0,R1)
	SUBS $32,R6
	BNE short1
	THREE
	PAIR(V0,V1,V2,V3,V4,V0,V1,V2,V3,V4)
	OUTLO(0,V4)
	SUBS $10,R3
	BNE ten1
done1:
	RET

TEXT STREAM_TWO(SB),NOSPLIT,$0-48
	START
	CMP $40,R7
	BLO ten2
	CMP $40,R3
	BLO ten2
forty2:
	FOUR
inner2:
	RIGHT2
	ALL(MM)
	SUBS $32,R6
	BNE inner2
	THREE
	OUT2(V0,V1,V2,V3,V4)
	OUT2(V5,V6,V7,V8,V9)
	OUT2(V10,V11,V12,V13,V14)
	OUT2(V15,V16,V17,V18,V19)
	MOVD R10,R1
	SUB $40,R3
	CMP $40,R3
	BHS forty2
	CBZ R3,done2
ten2:
	FIRST
short2:
	RIGHT2
	BLOCK(MM,0,R1)
	SUBS $32,R6
	BNE short2
	THREE
	OUT2(V0,V1,V2,V3,V4)
	SUBS $10,R3
	BNE ten2
done2:
	RET
