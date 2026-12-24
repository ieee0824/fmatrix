// No conditional in the hot loop selects the schedule. These
// versions live in the same research binary and use the same buffers.
#ifdef ONLY_RENAME
loop4:
	MOVWU.P 4(R3), R12
	ADDR0
	PREP0
	DOT0
	MOVWU.P 4(R3), R13
	ADDR1
	PREP1
	DOT1
	MOVWU.P 4(R3), R14
	ADDR2
	PREP2
	DOT2
	MOVWU.P 4(R3), R15
	ADDR3
	PREP3
	DOT3
	SUBS $4, R11, R11
	BGE loop4
#else
#ifdef LOOKAHEAD
	// Only load a future group after proving that four words remain.
	NEXT01
	NEXT23
	SUBS $4, R11, R11
	BLT drain
ahead:
	ADDR0
	ADDR1
	ADDR2
	PREP0
	ADDR3
	PREP1
	NEXT01
	DOT0
	PREP2
	DOT1
	PREP3
	NEXT23
	DOT2
	DOT3
	SUBS $4, R11, R11
	BGE ahead
drain:
	STAGED
#else
loop4:
#ifdef TWO_LOADS
	NEXT01
	NEXT23
#else
#ifdef SINGLE_UPDATE
	MOVWU.P 16(R3), R12
	MOVWU -12(R3), R13
	MOVWU -8(R3), R14
	MOVWU -4(R3), R15
#else
	MOVWU.P 4(R3), R12
	MOVWU.P 4(R3), R13
	MOVWU.P 4(R3), R14
	MOVWU.P 4(R3), R15
#endif
#endif
	STAGED
	SUBS $4, R11, R11
	BGE loop4
#endif
#endif
