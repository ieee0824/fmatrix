//go:build arm.6 && !purego

#include "textflag.h"

// A full unaligned word is assembled only from the four addressable
// bytes. A tail never loads a byte beyond its declared length.
#define BYTE_WORD(src,w,t) \
	MOVBU (src), w; \
	MOVBU 1(src), t; \
	ORR t<<8, w; \
	MOVBU 2(src), t; \
	ORR t<<16, w; \
	MOVBU 3(src), t; \
	ORR t<<24, w; \
	ADD $4, src

#define LAST(src,w,t,n) \
	MOVBU (src), w; \
	CMP $2, n; \
	MOVBU.GE 1(src), t; \
	ORR.GE t<<8, w; \
	MOVBU.GT 2(src), t; \
	ORR.GT t<<16, w

// One word covers two adjacent slots. R4 is the exclusive upper bound
// and stays zero until the first nonempty group. R6 selects even bytes.
#define SCAN(next) \
	CMP $0, R7; \
	BEQ next; \
	CMP $0, R4; \
	MOVW.EQ R2, R3; \
	ADD $2, R2, R4; \
	TST R6, R7; \
	ADD.NE $1, R5; \
	BIC.S R6, R7, R8; \
	ADD.NE $1, R5

TEXT ·scanSlice(SB),NOSPLIT|NOFRAME,$0-20
	MOVW src+0(FP), R0
	MOVW length+4(FP), R1
	MOVW $0, R2
	MOVW $4096, R3
	MOVW $0, R4
	MOVW $0, R5
	MOVW $0x00ff00ff, R6
	SUB.S $4, R1
	BLT partial
	TST $3, R0
	BNE bytes
aligned:
	MOVW.P 4(R0), R7
	SCAN(next)
next:
	ADD $2, R2
	SUB.S $4, R1
	BGE aligned
	B partial
bytes:
	BYTE_WORD(R0,R7,R8)
	SCAN(advance)
advance:
	ADD $2, R2
	SUB.S $4, R1
	BGE bytes
partial:
	ADD.S $4, R1
	BEQ done
	LAST(R0,R7,R8,R1)
	SCAN(done)
done:
	MOVW R3, first+8(FP)
	MOVW R4, end+12(FP)
	MOVW R5, count+16(FP)
	RET

// Move bytes 0,2 together, and then 1,3. The two weights occupy
// precisely the low half. Slot R3 is written as a 16-byte offset.
#define EMIT(next) \
	CMP $0, R4; \
	ADD.EQ $2, R3; \
	BEQ next; \
	MOVW R4>>8, R5; \
	AND $255, R4, R6; \
	AND $0xff00, R5, R7; \
	ORR.S R7, R6; \
	ORR.NE R3<<20, R6; \
	MOVW.NE.P R6, 4(R0); \
	ADD $1, R3; \
	AND $255, R5, R6; \
	MOVW R4>>24, R7; \
	ORR.S R7<<8, R6; \
	ORR.NE R3<<20, R6; \
	MOVW.NE.P R6, 4(R0); \
	ADD $1, R3

TEXT ·emitSlice(SB),NOSPLIT|NOFRAME,$0-16
	MOVW dst+0(FP), R0
	MOVW src+4(FP), R1
	MOVW length+8(FP), R2
	MOVW $0, R3
	SUB.S $4, R2
	BLT partial
	TST $3, R1
	BNE bytes
aligned:
	MOVW.P 4(R1), R4
	EMIT(next)
next:
	SUB.S $4, R2
	BGE aligned
	B partial
bytes:
	BYTE_WORD(R1,R4,R5)
	EMIT(advance)
advance:
	SUB.S $4, R2
	BGE bytes
partial:
	ADD.S $4, R2
	BEQ done
	LAST(R1,R4,R5,R2)
	EMIT(done)
done:
	MOVW dst+0(FP), R1
	SUB R1, R0
	MOVW R0>>2, R0
	MOVW R0, ret+12(FP)
	RET

// Pack both occupied slots of a four-byte word using conditional
// instructions. R14 holds the partial mask, R3 selects even lanes.
#define MASK2(r,a,b) \
	TST R3, r; \
	ORR.NE a, R14; \
	BIC.S R3, r, r; \
	ORR.NE b, R14

TEXT ·mask64(SB),NOSPLIT,$4-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW groups+8(FP), R2
	MOVW $0x00ff00ff, R3
mask:
	MOVW $0, R14
	MOVM.IA.W (R0), [R4-R9,R11,R12]
	MASK2(R4, $1, $2)
	MASK2(R5, $4, $8)
	MASK2(R6, $16, $32)
	MASK2(R7, $64, $128)
	MASK2(R8, $256, $512)
	MASK2(R9, $1024, $2048)
	MASK2(R11, $4096, $8192)
	MASK2(R12, $16384, $32768)
	MOVM.IA.W (R0), [R4-R9,R11,R12]
	MASK2(R4, $65536, $131072)
	MASK2(R5, $262144, $524288)
	MASK2(R6, $1048576, $2097152)
	MASK2(R7, $4194304, $8388608)
	MASK2(R8, $16777216, $33554432)
	MASK2(R9, $67108864, $134217728)
	MASK2(R11, $268435456, $536870912)
	MASK2(R12, $1073741824, $0x80000000)
	MOVW.P R14, 4(R1)
	SUB.S $1, R2
	BNE mask
	RET

// Assemble a word in R12 from the low bytes in R11 and a word read
// at an aligned address. Keep the unread high bytes in R11.
#define JOINMASK(r,a,b) \
	ORR r<<R8, R11, R12; \
	MOVW r>>R9, R11; \
	MASK2(R12,a,b)

// Read the one to three bytes before or after the 15 aligned words.
// 'shift' is the number of bits to read, always 8, 16 or 24.
#define EDGE(r,shift) \
	MOVBU.P 1(R0), r; \
	CMP $16, shift; \
	MOVBU.GE.P 1(R0), R12; \
	ORR.GE R12<<8, r; \
	MOVBU.GT.P 1(R0), R12; \
	ORR.GT R12<<16, r

TEXT ·mask64Skew(SB),NOSPLIT,$4-12
	MOVW src+0(FP), R0
	MOVW dst+4(FP), R1
	MOVW groups+8(FP), R2
	MOVW $0x00ff00ff, R3
	AND $3, R0, R9
	MOVW R9<<3, R9
	RSB $32, R9, R8
skew:
	MOVW $0, R14
	EDGE(R11,R8)
	MOVM.IA.W (R0), [R4-R7]
	JOINMASK(R4, $1, $2)
	JOINMASK(R5, $4, $8)
	JOINMASK(R6, $16, $32)
	JOINMASK(R7, $64, $128)
	MOVM.IA.W (R0), [R4-R7]
	JOINMASK(R4, $256, $512)
	JOINMASK(R5, $1024, $2048)
	JOINMASK(R6, $4096, $8192)
	JOINMASK(R7, $16384, $32768)
	MOVM.IA.W (R0), [R4-R7]
	JOINMASK(R4, $65536, $131072)
	JOINMASK(R5, $262144, $524288)
	JOINMASK(R6, $1048576, $2097152)
	JOINMASK(R7, $4194304, $8388608)
	MOVM.IA.W (R0), [R4-R6]
	JOINMASK(R4, $16777216, $33554432)
	JOINMASK(R5, $67108864, $134217728)
	JOINMASK(R6, $268435456, $536870912)
	EDGE(R4,R9)
	ORR R4<<R8, R11, R12
	MASK2(R12, $1073741824, $0x80000000)
	MOVW.P R14, 4(R1)
	SUB.S $1, R2
	BNE skew
	RET
