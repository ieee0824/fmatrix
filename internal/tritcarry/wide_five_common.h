// SMMLA's four output lanes hold two adjacent rows and two adjacent
// columns. Each row block holds five groups of q=n/2 accumulators.
// Their order is P,B,C,D,A so the final shifts can write directly to
// the original row pairs without shuffling any columns.
#define MM(d,n,m) WORD $(0x4e80a400+((m)<<16)+((n)<<5)+(d))
#define Q2(d,n,m) MM(d,n,m); MM(d+1,n,m+1)
#define Q3(d,n,m) Q2(d,n,m); MM(d+2,n,m+2)
#define Q4(d,n,m) Q2(d,n,m); MM(d+2,n,m+2); MM(d+3,n,m+3)
#define INIT \
	MOVD dst+0(FP),R0; MOVD z+8(FP),R1; MOVD w+16(FP),R2; \
	MOVD blocks+24(FP),R3; MOVD k+32(FP),R4; MOVD $3,R7; \
	VMOVI $253,V30.B16; VMOVI $85,V31.B16
#define RESET MOVD R2,R5; LSR $5,R4,R6
#define ZERO5(a,b,c,d,e) \
	VMOVI $0,a.B16; VMOVI $0,b.B16; VMOVI $0,c.B16; VMOVI $0,d.B16; VMOVI $0,e.B16
#define LOAD_LEFT VLD1.P 64(R1),[V20.B16,V21.B16,V22.B16,V23.B16]
#define LOAD4 VLD1.P 64(R5),[V24.B16,V25.B16,V26.B16,V27.B16]
#define LOAD3 VLD1.P 48(R5),[V24.B16,V25.B16,V26.B16]

