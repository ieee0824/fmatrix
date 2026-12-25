DATA ·pairOrder<>+0(SB)/8, $0x0705060403010200
DATA ·pairOrder<>+8(SB)/8, $0x0f0d0e0c0b090a08
GLOBL ·pairOrder<>(SB), RODATA|NOPTR, $16

// A sparse word has a 12-bit slot u at bit 20, a hole of four bits
// and two signed bytes. A variable 32-bit shift uses the bottom five
// bits of 16*u, i.e. 0 or 16. Only one half of the SDOT lane is active.
#define EXCEPTION \
	MOVWU.P 4(R3), R13; \
	LSR $21, R13, R14; \
	ADD R14<<4, R8, R14; \
	VLD1 (R14), [V24.B16]; \
	LSR $16, R13, R15; \
	AND $65535, R13, R16; \
	LSLW R15, R16, R16; \
	FMOVD R16, F16
