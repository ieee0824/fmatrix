// R0 walks dst, R1 is B, R2 walks the packed left matrix. LDR reads
// one complete signed-byte quartet into each of R5 (left), R6 (right)
// and optionally R7 (color). SXTB16 and SXTAB16, with rotations 0 and
// 8, keep lanes (0,2) in R8 and (1,3) in R9. No instruction below
// changes NZCV between testing a color and the last conditional add.
// With at most three terms, each signed halfword is in [-384,381].
#define PICK_SUM2 \
	WORD $0xe68f8075; WORD $0xe68f9475; \
	WORD $0xe6888076; WORD $0xe6899476
#define PICK_SUM3 \
	PICK_SUM2; WORD $0x16888077; WORD $0x16899477

// SXTH R5,R8 and SXTH R6,R9 recover the two low halfwords. ASR
// recovers the upper two. The register list is in output lane order.
#define PICK_STORE \
	WORD $0xe6bf5078; WORD $0xe6bf6079; \
	MOVW R8->16,R8; MOVW R9->16,R9; \
	MOVM.IA.W [R5,R6,R8,R9],(R0)

// One aligned load of three words holds four 24-bit records:
// R4 = X0 Y0 C0 X1, R11 = Y1 C1 X2 Y2, R12 = C2 X3 Y3 C3.
// Mask a field in place, letting LDR's shifter convert the masked
// byte to a word offset (LSL 2, LSR 6, or LSR 14).
#define PICK24_A \
	AND $255,R4,R5; AND $0xff00,R4,R6; \
	WORD $0xe7915105; WORD $0xe7916326
#define PICK24_B \
	MOVW R4>>24,R5; AND $255,R11,R6; \
	WORD $0xe7915105; WORD $0xe7916106
#define PICK24_C \
	AND $0xff0000,R11,R5; MOVW R11>>24,R6; \
	WORD $0xe7915725; WORD $0xe7916106
#define PICK24_D \
	AND $0xff00,R12,R5; AND $0xff0000,R12,R6; \
	WORD $0xe7915325; WORD $0xe7916726
