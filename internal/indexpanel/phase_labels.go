//go:build !armprobe || phaseprobe

package indexpanel

import "math/bits"

// A short pair of D tables never uses bit 16 of a direct reference.
// A long pair never needs bit 25 of the P index in the 14-phase stream.
// Shift past the omitted bit to make room for a redundant label bit.
func phaseOmitted(size int) uint32 {
	if size == 18 {
		return 0xffff
	}
	return 0x1ffffff
}

func phaseLabel(j int) uint32 {
	// Translate the first code to zero. The codebook is needed only
	// for packing. Its projections below are fixed instructions.
	labels := [14]uint32{0, 12, 8, 9, 22, 23, 20, 19, 16, 17, 31, 28, 29, 25}
	return labels[j]
}

func phaseFive(block *[32]uint32) {
	var out [32]uint32
	for i, v := range block {
		j := int(v >> 28)
		label := phaseLabel(j)
		for bit := range 5 {
			out[bit] |= (label >> bit & 1) << i
		}
		low := phaseOmitted(phaseAt(j, true).size)
		x := v&low | (v&0xfffffff)>>1&^low
		at, shift := 5+27*i/32, 27*i%32
		out[at] |= x << shift
		if shift > 5 {
			out[at+1] |= x >> (32 - shift)
		}
	}
	*block = out
}

// The 14 labels are sparse in the five-dimensional cube. Reading just
// the planes of a distinguishing projection suffices for each label.
func phaseTest(b *[32]uint32, j uint32) uint32 {
	switch j {
	case 0:
		return ^(b[3] | b[4])
	case 1:
		return b[2] &^ b[4]
	case 2:
		return b[3] &^ b[0] &^ b[2]
	case 3:
		return b[0] &^ b[4]
	case 4:
		return b[1] &^ b[0]
	case 5:
		return b[0] & b[2] &^ b[3]
	case 6:
		return b[2] &^ b[1] &^ b[3]
	case 7:
		return b[1] &^ b[2]
	case 8:
		return b[4] &^ b[0] &^ b[2]
	case 9:
		return b[0] &^ b[1] &^ b[3]
	case 10:
		return b[1] & b[3]
	case 11:
		return b[3] & b[4] &^ b[0]
	case 12:
		return b[0] & b[2] &^ b[1]
	case 13:
		return b[3] & b[4] &^ b[2]
	}
	return 0
}

func phaseFiveOutput(dst []int32, w []uint32, words []uint32, j uint32, p phaseLayout) {
	a, b, c := p.rowBases()
	low := phaseOmitted(p.size)
	for offset := 0; offset+32 <= len(words); offset += 32 {
		block := (*[32]uint32)(words[offset:])
		for r := phaseTest(block, j); r != 0; r &= r - 1 {
			i := bits.TrailingZeros32(r)
			at, shift := 5+27*i/32, 27*i%32
			x := block[at] >> shift
			if shift > 5 {
				x |= block[at+1] << (32 - shift)
			}
			v := x&low | ((x&0x7ffffff)&^low)<<1
			phaseOutput(dst, offset+i, phaseResult(w, v, a, b, c))
		}
	}
}
