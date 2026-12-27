//go:build !armprobe || code16probe

package indexpanel

import "math/bits"

// The exceptional pairs have |i-j|<=4. The last 16x16 square uses
// 103 special positions. Their ranks cost four 64-bit masks and four
// prefix counts, shared by every matrix. See FAST.md sections 5 and 6.
var codeNearMasks = [4]uint64{
	0x007f007f003f001f, 0x024003fc027e017f, 0xff007e003fe00b50, 0xf800fc00fe00fe00,
}
var codeNearPrefix = [4]byte{0, 25, 50, 78}

func codeNearUnused(k int) (int, int) {
	w := 3
	for int(codeNearPrefix[w]) > k {
		w--
	}
	mask := codeNearMasks[w]
	for n := k - int(codeNearPrefix[w]); n > 0; n-- {
		mask &= mask - 1
	}
	i := 64*w + bits.TrailingZeros64(mask)
	return 240 + i/16, 240 + i%16
}

// Convert an entry in the original 40-triple table to the new
// physical order. The local masks are now 1,3,5,4,2,6.
func codePhysical(i int) int {
	if i < 240 {
		return i/6*6 + [6]int{0, 4, 3, 5, 2, 1}[i%6]
	}
	return 240 + [16]int{5, 1, 2, 0, 3, 4, 7, 10, 14, 13, 15, 12, 11, 8, 6, 9}[i-240]
}

func codeNearEncode(a, b, d int) (int, int) {
	if d >= 2 {
		i := codePhysical(a)
		if b == 253 {
			v := i
			if v > 7 {
				v--
			}
			return codeNearUnused(80 + 2*v + (d & 1))
		}
		r := codePhysical(b) - 250
		if i%6 == 0 && r == 5 {
			return codeNearUnused(i / 6 * 2)
		}
		if i%6 == 5 && r == 0 {
			return codeNearUnused(i/6*2 + 1)
		}
		return i, i/6*6 + r
	}
	if a == b && d == 1 {
		return 255, 255
	}
	if a == 253 {
		switch b {
		case 245:
			a, b = 254, 241
		case 252:
			a, b = 255, 248
		}
	}
	x, y := codePhysical(a), codePhysical(b)
	if d == 1 {
		return max(x, y), min(x, y)
	}
	return min(x, y), max(x, y)
}

func codeNearDecode(i, j int) (int, int, int) {
	d := 0
	if i > j {
		d = 1
	}
	if uint(i-j+4) > 8 {
		return i, j, d
	}
	if i&j < 240 {
		if r := j - i/6*6; uint(r) < 6 {
			return i, 250 + r, 2
		}
		return i, j, d
	}
	s := 16*(i-240) + (j - 240)
	w := s / 64
	mask := codeNearMasks[w]
	bit := uint64(1) << (s % 64)
	if mask&bit == 0 {
		return i, j, d
	}
	k := int(codeNearPrefix[w]) + bits.OnesCount64(mask&(bit-1))
	if k < 80 {
		return 3*k + 2*(k&1), 255 - 5*(k&1), 2
	}
	if k == 102 {
		return 247, 247, 1
	}
	v := (k - 80) / 2
	if v >= 7 {
		v++
	}
	return v, 248, 2 + (k & 1)
}

func codeNearFinish(w []uint32, b []int8) {
	// P was generated in the ordinary order. Q and the 40 main
	// triples already use the desired order.
	x, y, z := roundEntry(w, 240), roundEntry(w, 241), roundEntry(w, 242)
	putRoundEntry(w, 240, roundAdd(y, z, false))
	putRoundEntry(w, 243, roundAdd(x, z, false))
	putRoundEntry(w, 244, roundAdd(x, y, false))
	putRoundEntry(w, 245, x)
	r := codeInput(b, 126, false)
	putRoundEntry(w, 246, roundAdd(x, r, false))
	putRoundEntry(w, 247, 0)
	putRoundEntry(w, 248, r)
	putRoundEntry(w, 249, roundAdd(roundEntry(w, 250), r, false))
	zz := codeInput(b, 127, false)
	putRoundEntry(w, 256, 0)
	putRoundEntry(w, 257, zz)
	putRoundEntry(w, 258, y)
	putRoundEntry(w, 259, roundAdd(y, zz, false))
}

// Portable reference shares the table generator. Cycle the values
// in a six-entry window rather than making a second full table.
func codeReorderGo(w []uint32) {
	for j := 0; j <= 240; j += 6 {
		var tmp [16]uint64
		n := 6
		if j == 240 {
			n = 16
		}
		for i := range n {
			tmp[i] = roundEntry(w, j+i)
		}
		for i := range n {
			putRoundEntry(w, codePhysical(j+i), tmp[i])
		}
	}
}
