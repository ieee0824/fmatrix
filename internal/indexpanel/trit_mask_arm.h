// Shared by dense and sparse readers. Callers save R14 and reserve end-4(SP).
// AND with 0x78 extracts a nibble and scales it by 8. R6 is consumed as
// an address before the second LDRD replaces R6,R7 with the negative sum.
#define OFFSETS(p,n) AND p,R11,R6; AND n,R11,R14
#define LOAD_PAIR(p,n) OFFSETS(p,n); WORD $0xe18240d6; WORD $0xe18260de
#define SUB_PAIR WORD $0xe6188f76; WORD $0xe6199f77
#define COMBINE WORD $0xe6188f14; WORD $0xe6199f15; SUB_PAIR
#define STEP(p,n) LOAD_PAIR(p,n); ADD $128,R2; COMBINE
#define READ8 MOVM.IA.W (R1),[R3,R12]

// Each LDM reads the next eight groups between the last lookup and its
// consumer. The final group rewinds the table pointer instead.
#define NEXT6 \
	STEP(R3>>5,R3>>9); STEP(R3>>13,R3>>17); STEP(R3>>21,R3>>25); \
	STEP(R12<<3,R12>>1); STEP(R12>>5,R12>>9); STEP(R12>>13,R12>>17)
#define MORE8 \
	LOAD_PAIR(R12>>21,R12>>25); ADD $128,R2; READ8; COMBINE; \
	STEP(R3<<3,R3>>1); NEXT6
#define FIRST7 \
	READ8; OFFSETS(R3<<3,R3>>1); WORD $0xe18280d6; WORD $0xe18260de; \
	ADD $128,R2; SUB_PAIR; NEXT6
#define END_GROUP(skip) \
	LOAD_PAIR(R12>>21,R12>>25); SUB $skip,R2; MOVW end-4(SP),R3; COMBINE
#define OUTPUT \
	WORD $0xe6bf4078; WORD $0xe6bf5079; MOVW R8->16,R6; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0)

// R3 keeps the packed scratch cursor during the second scan. Fetch the
// second half of each row as four single words instead of two LDMs.
#define FIRST3 \
	STEP(R12<<3,R12>>1); STEP(R12>>5,R12>>9); STEP(R12>>13,R12>>17)
#define ANOTHER4(offset) \
	LOAD_PAIR(R12>>21,R12>>25); ADD $128,R2; MOVW offset(R1),R12; \
	COMBINE; FIRST3
