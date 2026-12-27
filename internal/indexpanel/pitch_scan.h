// cutLUTARM's eight-bit scan with a register increment for every layout.
// LDRD R6,R7,[R2,R5] then SADD16 of each halfword pair. Every lane
// stays in [-16384,16256], even if every column is selected.
#define PITCH_BYTE \
	MOVBU.P 1(R1),R5; MOVW R5<<3,R5; \
	WORD $0xe18260d5; WORD $0xe6188f16; WORD $0xe6199f17; ADD R3,R2
#define PITCH_FOUR PITCH_BYTE; PITCH_BYTE; PITCH_BYTE; PITCH_BYTE
