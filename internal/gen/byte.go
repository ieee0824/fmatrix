package main

import "fmt"

// The ARMv6 wire format contains two rows per stream. Each 16-byte
// vector holds two consecutive 4-byte dot products from both rows.
// ZIP1/ZIP2 arrange four B columns to match the indexed SDOT operand.
func byteTile() {
	fmt.Fprintln(decl, "\n//go:noescape\nfunc byteTile(c *float32, a,b *byte, r,u *int16, d,stride int)")
	fmt.Fprintln(asm, "\nTEXT ·byteTile(SB), NOSPLIT, $0-56")
	for i, name := range []string{"c", "a", "b", "r", "u", "d", "stride"} {
		emit("MOVD %s+%d(FP), R%d", name, i*8, i)
	}
	ptr := [8]int{1, 7, 8, 9, 2, 10, 11, 12}
	for i, p := range ptr {
		if i%4 != 0 {
			emit("ADD R5<<1, R%d, R%d", ptr[i-1], p)
		}
	}
	for i := range 16 {
		emit("VEOR V%d.B16, V%d.B16, V%d.B16", i, i, i)
	}
	step := func(parts int) {
		for i, p := range ptr {
			if parts == 2 {
				emit("VLD1.P 16(R%d), [V%d.B16]", p, 16+i)
			} else {
				emit("VLD1 (R%d), [V%d.B8]", p, 16+i)
			}
		}
		for q := range parts {
			for j := range 2 {
				emit("VZIP%d V%d.D2, V%d.D2, V%d.D2", 1+q, 21+2*j, 20+2*j, 24+2*q+j)
			}
		}
		for q := range parts {
			for i := range 8 {
				for j := range 2 {
					dest, y, x, lane := 2*i+j, 24+2*q+j, 16+i/2, 2*q+i%2
					// SDOT (indexed), Q=1. Go assembly lacks this AdvSIMD mnemonic.
					ins := 0x4f80e000 | x<<16 | (lane&1)<<21 | (lane&2)<<10 | y<<5 | dest
					emit("WORD $0x%08x // SDOT V%d.4S, V%d.16B, V%d.4B[%d]", ins, dest, y, x, lane)
				}
			}
		}
	}
	emit("LSR $3, R5, R13")
	emit("CBZ R13, bytesTail")
	emit("bytesLoop:")
	step(2)
	emit("SUBS $1, R13")
	emit("BNE bytesLoop")
	emit("bytesTail:")
	emit("TBZ $2, R5, bytesStore")
	step(1)
	emit("bytesStore:")
	emit("CBZ R3, bytesRaw")
	emit("VLD1 (R4), [V16.H8]")
	emit("VSSHLL $0, V16.H4, V17.S4")
	emit("VSSHLL2 $0, V16.H8, V18.S4")
	for i := range 8 {
		emit("MOVH.P 2(R3), R7")
		emit("ADD $127, R7")
		emit("VDUP R7, V19.S4")
		for j := range 2 {
			d := 2*i + j
			emit("WORD $0x%08x // SCVTF V%d.4S, V%d.4S", 0x4e21d800|d<<5|d, d, d)
			emit("VSUB V%d.S4, V19.S4, V%d.S4", 17+j, 20+j)
			emit("VSHL $23, V%d.S4, V%d.S4", 20+j, 20+j)
			emit("VFMUL V%d.S4, V%d.S4, V%d.S4", 20+j, d, d)
		}
		emit("VST1.P [V%d.S4, V%d.S4], (R0)(R6)", 2*i, 2*i+1)
	}
	emit("RET")
	emit("bytesRaw:")
	for i := range 8 {
		emit("VST1.P [V%d.S4, V%d.S4], (R0)(R6)", 2*i, 2*i+1)
	}
	emit("RET")
}
