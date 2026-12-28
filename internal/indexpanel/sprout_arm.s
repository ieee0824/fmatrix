//go:build arm.6 && armprobe && sproutprobe && !purego

#include "textflag.h"

// R0 source, R1 masks, R2 orientations, R3 validation. OR the
// *unshifted* inputs before packing so no bad high bit is discarded.
// At the end of each load group R8,R9,R6,R7 hold rows 0..7,8..15,
// 16..23 and 24..31. R11 is the byte swap mask.
#define NEXT(reg,shift) \
    MOVW.P 128(R0),R4; ORR R4,R3; ORR R4<<shift,reg
#define ROWS(reg) \
    MOVW.P 128(R0),reg; ORR reg,R3; \
    NEXT(reg,1); NEXT(reg,2); NEXT(reg,3); NEXT(reg,4); \
    NEXT(reg,5); NEXT(reg,6); NEXT(reg,7)
#define ZIP(a,b) \
    EOR b<<8,a,R4; AND R11,R4; EOR R4,a; EOR R4>>8,b
// PKHBT R4,R8,R6,LSL #16. PKHTB R6,R6,R8,ASR #16.
// PKHBT R5,R9,R7,LSL #16. PKHTB R7,R7,R9,ASR #16.
#define ZIPHALF \
    WORD $0xe6884816; WORD $0xe6866858; \
    WORD $0xe6895817; WORD $0xe6877859
#define INVERT(bit,reg) TST $bit,R14; MVN.NE reg,reg
#define STORE(a,b,c,d) \
    ZIP(R8,R9); ZIP(R6,R7); ZIPHALF; \
    INVERT(a,R4); INVERT(b,R5); INVERT(c,R6); INVERT(d,R7); \
    MOVM.IA.W [R4-R7],(R1)
#define COLUMN(a,b,c,d) \
    ROWS(R8); ROWS(R9); ROWS(R6); ROWS(R7); \
    SUB $4096,R0; ADD $4,R0; STORE(a,b,c,d)

#define ENTER \
    MOVW src+0(FP),R0; MOVW mask+4(FP),R1; MOVW flip+8(FP),R2; MOVW $0,R3
#define LEAVE \
    MOVW $0xfefefefe,R2; AND R2,R3; MOVW R3,bad+12(FP); RET

TEXT ·sproutFourARM(SB),NOSPLIT,$4-16
    ENTER
    MOVW $0xff00ff00,R11
    MOVW $16,R12
four:
    MOVBU.P 1(R2),R14
    COLUMN(1,2,4,8)
    COLUMN(16,32,64,128)
    SUB.S $1,R12
    BNE four
    LEAVE

// Sweep 16 columns at once. Stage four groups of four words inside
// mask[128:256] before creating the masks. ADV reads the contiguous
// bytes from one row, without crossing the 128-column boundary.
#define ADV(shift) \
    MOVM.IA (R0),[R8,R9,R11,R12]; ADD $128,R0; \
    ORR R8,R3; ORR R9,R3; ORR R11,R3; ORR R12,R3; \
    ORR R8<<shift,R4; ORR R9<<shift,R5; ORR R11<<shift,R6; ORR R12<<shift,R7
#define RESTORE(a,b,c,d) \
    MOVW a(R1),R8; MOVW b(R1),R9; MOVW c(R1),R6; MOVW d(R1),R7

TEXT ·sproutWideARM(SB),NOSPLIT,$4-16
    ENTER
wide:
    ADD $512,R1
    MOVW $4,R14
eight:
    MOVM.IA (R0),[R4-R7]
    ADD $128,R0
    ORR R4,R3; ORR R5,R3; ORR R6,R3; ORR R7,R3
    ADV(1); ADV(2); ADV(3); ADV(4); ADV(5); ADV(6); ADV(7)
    MOVM.IA.W [R4-R7],(R1)
    SUB.S $1,R14
    BNE eight
    SUB $4096,R0
    ADD $16,R0
    SUB $576,R1
    MOVW $0xff00ff00,R11
    MOVBU.P 1(R2),R14
    RESTORE(512,528,544,560)
    STORE(1,2,4,8)
    RESTORE(500,516,532,548)
    STORE(16,32,64,128)
    MOVBU.P 1(R2),R14
    RESTORE(488,504,520,536)
    STORE(1,2,4,8)
    RESTORE(476,492,508,524)
    STORE(16,32,64,128)
    MOVW mask+4(FP),R12
    ADD $512,R12
    CMP R12,R1
    BNE wide
    LEAVE

// Each intersection consumes both children on exactly those rows.
// Write even empty parents since the masks are reused by the next block.
TEXT ·sproutMergeARM(SB),NOSPLIT,$0-12
    MOVW mask+0(FP),R0
    ADD $512,R0,R1
    MOVW pairs+4(FP),R2
    MOVW count+8(FP),R3
merge:
    MOVBU.P 1(R2),R4
    MOVBU.P 1(R2),R5
    WORD $0xe7906104 // LDR R6,[R0,R4,LSL #2]
    WORD $0xe7907105 // LDR R7,[R0,R5,LSL #2]
    AND.S R6,R7,R8
    MOVW.P R8,4(R1)
    BEQ skip
    EOR R8,R6
    EOR R8,R7
    WORD $0xe7806104 // STR R6,[R0,R4,LSL #2]
    WORD $0xe7807105 // STR R7,[R0,R5,LSL #2]
skip:
    SUB.S $1,R3
    BNE merge
    RET

// Parallel counts in 2-, 4- and 8-bit lanes. No carry escapes a
// lane. Multiply by 0x01010101 to sum all bytes in the high lane.
TEXT ·sproutCountARM(SB),NOSPLIT,$0-12
    MOVW mask+0(FP),R0
    MOVW last+4(FP),R1
    MOVW $0,R2
    MOVW $0x55555555,R3
    MOVW $0x33333333,R4
    MOVW $0x0f0f0f0f,R5
    MOVW $0x01010101,R6
count:
    MOVW.P 4(R0),R7
    AND R7>>1,R3,R8
    SUB R8,R7
    AND R7>>2,R4,R8
    AND R4,R7
    ADD R8,R7
    ADD R7>>4,R7
    AND R5,R7
    MUL R6,R7,R8
    ADD R8>>24,R2
    SUB.S $1,R1
    BNE count
    MOVW R2,count+8(FP)
    RET

// One call spans both scatter and copy. Cursor addresses live only
// during this NOSPLIT call. The highest bit corresponds to cursor 0.
// The children removed in Merge guarantee <=128 bytes per row.
#define PUSH(w,hit,done) \
    CMP $0,w; BEQ done; \
hit: CLZ w,R8; WORD $0xe7919108; BIC.S R12>>R8,w; MOVB.P R3,1(R9); \
    WORD $0xe7819108; BNE hit; \
done: ADD $1,R3
// LDR R9,[R1,R8,LSL #2] and STR R9,[R1,R8,LSL #2] above.

TEXT ·sproutEmitARM(SB),NOSPLIT,$4-28
    MOVW b+0(FP),R0
    ADD $1152,R0,R1
    MOVW R1,R2
    ADD $1024,R0,R3
init:
    MOVW.W R2,-4(R1)
    ADD $128,R2
    CMP R3,R1
    BNE init
    MOVW limit+16(FP),R2
    MOVW $0,R3
    MOVW $0x80000000,R12
scan:
    MOVM.IA.W (R0),[R4-R7]
    PUSH(R4,hit0,done0)
    PUSH(R5,hit1,done1)
    PUSH(R6,hit2,done2)
    PUSH(R7,hit3,done3)
    CMP R2,R3
    BNE scan

    MOVW dst+4(FP),R0
    MOVW capacity+8(FP),R2
    ADD R0,R2
    ADD $128,R1
    MOVW R1,R3
    MOVW n+12(FP),R4
row:
    MOVW.W -4(R1),R5
    SUB R3,R5
    SUB R0,R2,R6
    CMP R5,R6
    BLS short
    MOVB.W R5,-1(R2)
    MOVW R3,R7
    SUB.S $4,R5
    BLT tail
words:
    MOVW.P 4(R7),R8
    MOVW.P R8,4(R0)
    SUB.S $4,R5
    BGE words
tail:
    ADD.S $4,R5
    BEQ next
bytes:
    MOVBU.P 1(R7),R8
    MOVB.W R8,-1(R2)
    SUB.S $1,R5
    BNE bytes
next:
    ADD $128,R3
    SUB.S $1,R4
    BNE row
    MOVW dst+4(FP),R7
    SUB R7,R0
    MOVW capacity+8(FP),R8
    ADD R7,R8
    SUB R2,R8
    MOVW R0,head+20(FP)
    MOVW R8,trail+24(FP)
    RET
short:
    MOVW $-1,R0
    MOVW $0,R8
    MOVW R0,head+20(FP)
    MOVW R8,trail+24(FP)
    RET
