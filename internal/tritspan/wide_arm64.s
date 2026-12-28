//go:build !purego

#include "textflag.h"

// The transposed right is shared with the five- and six-product readers.
// R0=dst, R1=left cursor, R2=packed right, R3=rows remaining, R4=depth.
// The low and high 64-bit halves of each destination are neighboring rows.
#define START \
	MOVD dst+0(FP),R0; MOVD left+8(FP),R1; MOVD right+16(FP),R2; \
	MOVD m+24(FP),R3; MOVD k+32(FP),R4; MOVD $4,R7; VDUP R7,V31.S4
#define RESET MOVD R2,R5; LSR $5,R4,R6
#define ZERO4(a,b,c,d) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16
#define ZERO12 \
	ZERO4(V0,V1,V2,V3); ZERO4(V4,V5,V6,V7); ZERO4(V8,V9,V10,V11)
#define ZERO24 \
	ZERO12; ZERO4(V12,V13,V14,V15); ZERO4(V16,V17,V18,V19); ZERO4(V20,V21,V22,V23)
#define ZERO16 ZERO12; ZERO4(V12,V13,V14,V15)
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define SIX(d,n) MM(d,n,28); MM(d+1,n,29); MM(d+2,n,30)
#define EIGHT(d,n) MM(d,n,24); MM(d+1,n,25); MM(d+2,n,26); MM(d+3,n,27)
#define READ6 VLD1.P 48(R5),[V28.B16,V29.B16,V30.B16]
#define READ8 VLD1.P 64(R5),[V24.B16,V25.B16,V26.B16,V27.B16]

// 24 accumulators + two left inputs + two temporary prefixes + three
// right pairs + factor four. Reuse V26,V27 as soon as SMMLA consumes
// the previous prefix. Each group of sixteen rows reads B just once.
#define ROWS16_6 \
	FLDPQ.P 32(R1),(F24,F25); READ6; \
	VSRSHR $6,V24.B16,V26.B16; VSRSHR $6,V25.B16,V27.B16; \
	SIX(9,24); SIX(21,25); \
	SIX(0,26); VSRSHR $4,V24.B16,V26.B16; \
	SIX(12,27); VSRSHR $4,V25.B16,V27.B16; \
	SIX(3,26); VSRSHR $2,V24.B16,V26.B16; \
	SIX(15,27); VSRSHR $2,V25.B16,V27.B16; \
	SIX(6,26); SIX(18,27)
#define PREFIX \
	VSRSHR $6,V16.B16,V17.B16; VSRSHR $4,V16.B16,V18.B16; VSRSHR $2,V16.B16,V19.B16
#define ROWS8_6 \
	FMOVQ.P 16(R1),F16; READ6; PREFIX; \
	SIX(9,16); SIX(0,17); SIX(3,18); SIX(6,19)
#define ROWS8_8 \
	VLD1.P (R1)(R8),[V16.B16]; READ8; PREFIX; \
	EIGHT(12,16); EIGHT(0,17); EIGHT(4,18); EIGHT(8,19)

// Descending order leaves each predecessor intact until its last use.
// MLS wraps in 32 bits. Each final answer has magnitude at most 128*k.
#define SUB4(src,dst) VMLS V31.S4,src.S4,dst.S4
#define RECOVER6(a,b,c,d,e,f,g,h,i,j,k,l) \
	SUB4(g,j); SUB4(h,k); SUB4(i,l); \
	SUB4(d,g); SUB4(e,h); SUB4(f,i); \
	SUB4(a,d); SUB4(b,e); SUB4(c,f); \
	VST3.P [a.D2,b.D2,c.D2],48(R0); VST3.P [d.D2,e.D2,f.D2],48(R0); \
	VST3.P [g.D2,h.D2,i.D2],48(R0); VST3.P [j.D2,k.D2,l.D2],48(R0)
#define OUT6 RECOVER6(V0,V1,V2,V3,V4,V5,V6,V7,V8,V9,V10,V11)
#define OUT8 \
	SUB4(V8,V12); SUB4(V9,V13); SUB4(V10,V14); SUB4(V11,V15); \
	SUB4(V4,V8); SUB4(V5,V9); SUB4(V6,V10); SUB4(V7,V11); \
	SUB4(V0,V4); SUB4(V1,V5); SUB4(V2,V6); SUB4(V3,V7); \
	VST4.P [V0.D2,V1.D2,V2.D2,V3.D2],64(R0); \
	VST4.P [V4.D2,V5.D2,V6.D2,V7.D2],64(R0); \
	VST4.P [V8.D2,V9.D2,V10.D2,V11.D2],64(R0); \
	VST4.P [V12.D2,V13.D2,V14.D2,V15.D2],64(R0)

// The last 1..7 rows use the existing exact-size two-bit field format.
// For an odd row the high half of V16 is irrelevant. Issue only an
// eight-byte load and store only the low row of each accumulator.
#define DIGITS \
	VSSHR $6,V16.B16,V17.B16; VSHL $2,V16.B16,V18.B16; \
	VSHL $4,V16.B16,V19.B16; VSHL $6,V16.B16,V20.B16; \
	VSSHR $6,V18.B16,V18.B16; VSSHR $6,V19.B16,V19.B16; VSSHR $6,V20.B16,V20.B16
#define TAIL6 \
	DIGITS; READ6; SIX(0,17); READ6; SIX(0,18); READ6; SIX(0,19); READ6; SIX(0,20)
#define TAIL8 \
	DIGITS; READ8; EIGHT(0,17); READ8; EIGHT(0,18); READ8; EIGHT(0,19); READ8; EIGHT(0,20)
#define INIT6 RESET; VMOVI $0,V0.B16; VMOVI $0,V1.B16; VMOVI $0,V2.B16
#define INIT8 RESET; ZERO4(V0,V1,V2,V3)

TEXT ·spanWide6(SB),NOSPLIT,$0-40
	START
	CMP $16,R3
	BLO eight6
next6:
	RESET
	ZERO24
depth16:
	ROWS16_6; ROWS16_6; ROWS16_6; ROWS16_6
	SUBS $1,R6
	BNE depth16
	OUT6
	RECOVER6(V12,V13,V14,V15,V16,V17,V18,V19,V20,V21,V22,V23)
	SUB $16,R3
	CMP $16,R3
	BHS next6
eight6:
	TBZ $3,R3,pairs6
	RESET
	ZERO12
depth6:
	ROWS8_6; ROWS8_6; ROWS8_6; ROWS8_6
	SUBS $1,R6
	BNE depth6
	OUT6
	SUB $8,R3
pairs6:
	CMP $2,R3
	BLO single6
	INIT6
pair6:
	FMOVQ.P 16(R1),F16
	TAIL6
	SUBS $1,R6
	BNE pair6
	VST3.P [V0.D2,V1.D2,V2.D2],48(R0)
	SUB $2,R3
	B pairs6
single6:
	CBZ R3,done6
	INIT6
one6:
	FMOVD.P 8(R1),F16
	TAIL6
	SUBS $1,R6
	BNE one6
	VZIP1 V1.D2,V0.D2,V4.D2
	FMOVQ.P F4,16(R0)
	FMOVD F2,(R0)
done6:
	RET

// Sixteen rows times eight columns would consume all 32 vector
// registers before decoding any input. Walk each 16-row tile twice,
// taking the even and odd 16-byte chunks at stride 32. A final eight
// rows use the same body at stride 16.
TEXT ·spanWide8(SB),NOSPLIT,$0-40
	START
block8:
	CMP $16,R3
	BLO eight8
	ADD $16,R1,R9
	MOVD $32,R8
	B next8
eight8:
	TBZ $3,R3,pairs8
	MOVD $16,R8
	MOVD $0,R9
next8:
	RESET
	ZERO16
depth8:
	ROWS8_8; ROWS8_8; ROWS8_8; ROWS8_8
	SUBS $1,R6
	BNE depth8
	OUT8
	SUB $8,R3
	CBZ R9,advanced8
	MOVD R9,R1
	MOVD $0,R9
	B next8
advanced8:
	TBZ $5,R8,pairs8
	SUB $16,R1
	B block8
pairs8:
	CMP $2,R3
	BLO single8
	INIT8
pair8:
	FMOVQ.P 16(R1),F16
	TAIL8
	SUBS $1,R6
	BNE pair8
	VST4.P [V0.D2,V1.D2,V2.D2,V3.D2],64(R0)
	SUB $2,R3
	B pairs8
single8:
	CBZ R3,done8
	INIT8
one8:
	FMOVD.P 8(R1),F16
	TAIL8
	SUBS $1,R6
	BNE one8
	VZIP1 V1.D2,V0.D2,V4.D2
	VZIP1 V3.D2,V2.D2,V5.D2
	FSTPQ (F4,F5),(R0)
done8:
	RET
