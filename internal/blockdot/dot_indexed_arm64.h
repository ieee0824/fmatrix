// Go does not encode the register-offset form of FMOVQ. Shifted
// loads checked against clang's AArch64 integrated assembler.
#define ADDR0 LSR $21, R12, R16; WORD $0x3cf07918 // LDR Q24, [X8, X16, LSL #4]
#define ADDR1 LSR $21, R13, R17; WORD $0x3cf17919 // LDR Q25, [X8, X17, LSL #4]
#define ADDR2 LSR $21, R14, R19; WORD $0x3cf3791a // LDR Q26, [X8, X19, LSL #4]
#define ADDR3 LSR $21, R15, R20; WORD $0x3cf4791b // LDR Q27, [X8, X20, LSL #4]

// Low halfwords, shift parity, then the dense weight permutation.
DATA ·decodeMasks<>+0(SB)/8, $0x0000ffff0000ffff
DATA ·decodeMasks<>+8(SB)/8, $0x0000ffff0000ffff
DATA ·decodeMasks<>+16(SB)/8, $0x0000001000000010
DATA ·decodeMasks<>+24(SB)/8, $0x0000001000000010
DATA ·decodeMasks<>+32(SB)/8, $0x0705060403010200
DATA ·decodeMasks<>+40(SB)/8, $0x0f0d0e0c0b090a08
GLOBL ·decodeMasks<>(SB), RODATA|NOPTR, $48
