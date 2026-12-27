// R1 holds the most recently read aligned word throughout a block.
// R4's low bits are the next row. Bits above it can be arbitrary.
#define BEGIN MOVW.P 4(R2),R1; MOVW R1,R4
#define INSIDE(pos) MOVW R1>>pos,R4
#define ACROSS(pos) \
	MOVW R1>>pos,R4; MOVW.P 4(R2),R1; ORR R1<<(32-pos),R4

// Extract inclusive start, exclusive end, with an optional low shift.
// Only for a field starting at zero can a low shift be folded into the
// mask. Otherwise preceding bits would enter the byte offset.
#define FIELD(start,end,lo,reg) \
	MOVW R4<<(32-end),reg; MOVW reg>>(32-end+start-lo),reg
#define FIRST WORD $0xe18380d5
#define OTHER WORD $0xe18360d5
#define FINISH \
	WORD $0xe6388f16; WORD $0xe6399f17; \
	WORD $0xe6bf4078; MOVW R8->16,R5; WORD $0xe6bf6079; MOVW R9->16,R7; \
	MOVM.IA.W [R4-R7],(R0)
#define DIRECT(mid,end) \
	FIELD(0,mid,3,R5); FIRST; FIELD(mid,end,0,R5); MOVW R5<<3,R5; OTHER; FINISH
// The second LDRD in FIXED uses R12 for the base of the right window.
#define FIXED \
	FIELD(0,9,3,R5); FIRST; FIELD(9,18,0,R5); MOVW R5<<3,R5; WORD $0xe18c60d5; FINISH
#define LOOKUP \
	FIELD(8,17,0,R5); MOVW R5<<3,R5; FIRST; FIELD(0,13,1,R5); ADD R12,R5; MOVHU (R5),R5; \
	MOVW R5<<3,R5; OTHER; FINISH
#define BLOCK \
	FIELD(0,9,3,R5); FIRST; FIELD(4,15,0,R5); ADD R12,R5; MOVBU (R5),R6; \
	FIELD(15,17,0,R5); ADD R6<<2,R5; MOVW R5<<3,R5; OTHER; FINISH
#define ORBIT \
	FIELD(4,13,0,R5); ADD R5<<1,R12,R5; MOVHU (R5),R6; \
	FIELD(13,17,0,R5); MUL R11,R5,R7; AND $63,R6,R5; ADD R5<<1,R7,R5; \
	TST $1,R4; ADD.NE $1,R5; MOVW R5<<3,R5; FIRST; \
	ADD R6>>6,R7; MOVW R4>>1,R5; AND $7,R5; ADD R7,R5; \
	CMP $836,R5; SUB.CS $836,R5; MOVW R5<<3,R5; OTHER; FINISH
#define SCALED(mid,end) \
	FIELD(0,mid,2,R5); ADD R12,R5; MOVW (R5),R5; FIELD(mid,end,0,R6); MULA R11,R6,R5,R7
#define SCALE6 \
	SCALED(10,17); MOVW R7>>22,R5; MOVW R5<<3,R5; FIRST; \
	MOVW R7<<22,R5; MOVW R5>>19,R5; OTHER; FINISH
#define SCALE7 \
	SCALED(9,14); MOVW R7<<16,R5; MOVW R5>>22,R5; MOVW R5<<3,R5; FIRST; \
	FIELD(14,17,0,R5); ADD R7>>22,R5; MOVW R5<<3,R5; OTHER; FINISH
