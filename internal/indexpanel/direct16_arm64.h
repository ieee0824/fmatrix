// B has four signed bytes per position. Load 16 explicit positions.
// Widen before adding even the first two terms (-128 + -128).
#define DIRECT4(a,b,c,d) \
	MOVBU a(R2), R6; MOVBU b(R2), R7; MOVBU c(R2), R8; MOVBU d(R2), R9; \
	FMOVS (R1)(R6<<2), F16; FMOVS (R1)(R7<<2), F17; \
	FMOVS (R1)(R8<<2), F18; FMOVS (R1)(R9<<2), F19

// Input positions at R2, right 4-vectors at R1, result in V0.H4.
// Four SADDLs start the accumulators, eight SADDWs consume the rest.
// Both contiguous output and full-row scatter use this exact sequence.
#define SUM16 \
	DIRECT4(0,1,2,3); \
	WORD $0x0e310200; \
	WORD $0x0e330241; \
	DIRECT4(4,5,6,7); \
	WORD $0x0e310202; \
	WORD $0x0e330243; \
	DIRECT4(8,9,10,11); \
	WORD $0x0e301000; \
	WORD $0x0e311021; \
	WORD $0x0e321042; \
	WORD $0x0e331063; \
	DIRECT4(12,13,14,15); \
	ADD $16, R2; \
	WORD $0x0e301000; \
	WORD $0x0e311021; \
	WORD $0x0e321042; \
	WORD $0x0e331063; \
	VADD V1.H4, V0.H4, V0.H4; \
	VADD V3.H4, V2.H4, V2.H4; \
	VADD V2.H4, V0.H4, V0.H4
