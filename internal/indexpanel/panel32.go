//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe)

package indexpanel

// Swap bit h of a row number with bit h of a column number. The
// progression visits precisely the indices with bit h clear.
// Keep the distances and masks immediate on 32-bit targets.
func panelTranspose(z *[32]uint32) {
	for i := 0; i < 32; i = (i + 2) &^ 1 {
		a, b := z[i], z[i+1]
		d := (a>>1 ^ b) & 0x55555555
		z[i], z[i+1] = a^d<<1, b^d
	}
	for i := 0; i < 32; i = (i + 3) &^ 2 {
		a, b := z[i], z[i+2]
		d := (a>>2 ^ b) & 0x33333333
		z[i], z[i+2] = a^d<<2, b^d
	}
	for i := 0; i < 32; i = (i + 5) &^ 4 {
		a, b := z[i], z[i+4]
		d := (a>>4 ^ b) & 0x0f0f0f0f
		z[i], z[i+4] = a^d<<4, b^d
	}
	for i := 0; i < 32; i = (i + 9) &^ 8 {
		a, b := z[i], z[i+8]
		d := (a>>8 ^ b) & 0x00ff00ff
		z[i], z[i+8] = a^d<<8, b^d
	}
	for i := 0; i < 32; i = (i + 17) &^ 16 {
		a, b := z[i], z[i+16]
		d := (a>>16 ^ b) & 0x0000ffff
		z[i], z[i+16] = a^d<<16, b^d
	}
}

// At most 1 KiB for the current 32 columns. Unused words in each
// column stay zero across panels of the same dictionary. Start
// with a fresh panel when the row count changes.
type mendPanel [32]walshBits

func (p *mendPanel) load(terms []peelMask, word int) bool {
	var active uint32
	for tile := 0; len(terms) != 0; tile++ {
		var z [32]uint32
		n := min(32, len(terms))
		var any uint32
		for i, row := range terms[:n] {
			z[i] = row[word]
			any |= z[i]
		}
		active |= any
		if any != 0 {
			panelTranspose(&z)
		}
		for j, chunk := range z {
			p[j][tile] = chunk
		}
		terms = terms[n:]
	}
	return active != 0
}
