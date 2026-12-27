// Tables are contiguous six-byte records. The first groups have
// successors, so their 64-bit loads may contain two extra high bytes.
// The final base is biased -2. Its last field is read with no overrun.
#define GET48(off,width,base,r) \
	UBFX $off,R8,$width,r; ADD r<<1,r,r; ADD r<<1,base,r; MOVD (r),r
#define OUTPUT48 \
	EOR R16,R9,R9; \
	SBFX $0,R9,$12,R10; SBFX $12,R9,$12,R11; \
	SBFX $24,R9,$12,R12; SBFX $36,R9,$12,R13; \
	STPW (R10,R11),(R0); STPW (R12,R13),8(R0); ADD $16,R0; SUBS $1,R3
