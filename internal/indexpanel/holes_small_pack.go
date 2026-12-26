//go:build !armprobe || widthprobe

package indexpanel

import "math/bits"

// The 7 cyclic types are given in representative order. Rotating the
// labels must never change which of the three side bits refers to a point.
func threeLabels17(t, a int) (int, int, int) {
	pair := [7][2]int{{1, 2}, {1, 3}, {2, 3}, {1, 4}, {2, 4}, {1, 5}, {2, 5}}[t]
	return a, wrap11(a + pair[0]), wrap11(a + pair[1])
}

func threeSides17(t, a, hi int) int {
	x, y, z := threeLabels17(t, a)
	return hi>>x&1 | (hi>>y&1)<<1 | (hi>>z&1)<<2
}

func threeBits17(t, a int) int {
	x, y, z := threeLabels17(t, a)
	return 1<<x | 1<<y | 1<<z
}

func hint17(h byte, a int, direct bool) (int, int) {
	if direct {
		return int(h >> 4), wrap11(int(h&15) + a)
	}
	return int(h) % 7, wrap11(int(h)/7 + a)
}

func makeSmallRecipes17(direct bool) []uint16 {
	out := make([]uint16, 836)
	for a := range 11 {
		for c := range 11 {
			if a == c {
				continue
			}
			for side := range 2 {
				out[double17(a, c, side)] = holeKey(a, a+11, c+11*side)
			}
		}
		for t := range 7 {
			x, y, z := threeLabels17(t, a)
			base := 220 + 8*(7*a+t)
			if direct {
				base = 220 + 8*(11*t+a)
			}
			for side := range 8 {
				out[base+side] = holeKey(x+11*(side&1), y+11*(side>>1&1), z+11*(side>>2))
			}
		}
	}
	return out
}

// The 4- and 6-color masks fit disjoint parts of one 11-bit index.
// Entries hold phase, hint number and (only in the direct case) S type.
type smallInverse17 [2048]uint16

func (tab *smallInverse17) init(direct bool) {
	for a := range 11 {
		for i := range 42 {
			var x, y, s, t, code int
			if !direct {
				s, x = hint17(pairHints17[2*i], a, false)
				t, y = hint17(pairHints17[2*i+1], a, false)
				code = i<<4 | a
			} else {
				x = a
				lo := 0
				if i >= 29 {
					s, lo = 2, 29
				} else if i >= 19 {
					s, lo = 1, 19
				}
				t, y = hint17(directHints17[i], a, true)
				code = s<<10 | (i-lo)<<4 | a
			}
			tab[threeBits17(s, x)|threeBits17(t, y)] = uint16(code)
		}
		for i := range 30 {
			h := pairHints17[84+i]
			if direct {
				h = directHints17[42+i]
			}
			t, y := hint17(h, a, direct)
			tab[1<<a|threeBits17(t, y)] = uint16(i<<4 | a)
		}
	}
}

func orient17(x int) (a, b, d int) {
	a = bits.TrailingZeros(uint(x))
	b = bits.TrailingZeros(uint(x & (x - 1)))
	if b-a > 5 {
		a, b = b, a
	}
	return a, b, wrap11(b + 11 - a)
}

func (tab *smallInverse17) shape(mask int) int {
	low, hi := mask&2047, mask>>11
	both, one := low&hi, low^hi
	code := int(tab[one])
	i, a := code>>4, code&15
	switch bits.OnesCount(uint(both)) {
	case 0:
		s, x := hint17(pairHints17[2*i], a, false)
		t, y := hint17(pairHints17[2*i+1], a, false)
		return i<<10 | a<<6 | threeSides17(t, y, hi)<<3 | threeSides17(s, x, hi)
	case 1:
		t, y := hint17(pairHints17[84+i], a, false)
		q := double17(bits.TrailingZeros(uint(both)), a, 0)
		return 65536 | i<<11 | q<<3 | threeSides17(t, y, hi)<<1 | hi>>a&1
	case 2:
		u, _, d := orient17(both)
		x, y, w := orient17(one)
		return 48<<10 | (5*u+d-1)<<8 | (5*x+w-1)<<2 | (hi>>y&1)<<1 | hi>>x&1
	default:
		x := bits.TrailingZeros(uint(both))
		both &= both - 1
		y := bits.TrailingZeros(uint(both))
		z := bits.TrailingZeros(uint(both & (both - 1)))
		return 44<<10 | z<<8 | y<<4 | x
	}
}

func (tab *smallInverse17) first(mask int) int {
	low, hi := mask&2047, mask>>11
	both, one := low&hi, low^hi
	code := int(tab[one])
	var s, v int
	switch bits.OnesCount(uint(both)) {
	case 0:
		j, a, i := code>>10, code&15, code>>4&63
		offset := [3]int{0, 19, 29}[j]
		t, y := hint17(directHints17[offset+i], a, true)
		s = 220 + 8*(11*j+a) + threeSides17(j, a, hi)
		v = 8*i + threeSides17(t, y, hi)
	case 1:
		i, c := code>>4, code&15
		t, y := hint17(directHints17[42+i], c, true)
		a := bits.TrailingZeros(uint(both))
		s = double17(a, c, hi>>c&1)
		j := i - directStart17(s/2%10+1)
		if j < 0 {
			j += 30
		}
		v = 8*(2+j) + threeSides17(t, y, hi)
	case 2:
		a, _, u := orient17(both)
		c, e, z := orient17(one)
		s = double17(a, c, hi>>c&1)
		d := s/2%10 + 1
		p := min(d, 11-d)
		if d > 5 {
			u, z = z, u
		}
		k := 3*min(u-1, 5-p) + 4*max(0, u-1-(5-p)) + z - 1
		if z > p {
			k--
		}
		if z > p+u {
			k--
		}
		v = 2*k + hi>>e&1
	default:
		a := bits.TrailingZeros(uint(both))
		both &= both - 1
		b := bits.TrailingZeros(uint(both))
		c := bits.TrailingZeros(uint(both & (both - 1)))
		s = double17(a, c, 0)
		d := s/2%10 + 1
		v = 2*(15+min(d, 11-d)) + b - a - 1
	}
	return s | v<<9
}

// PackSmallHoles uses 72 bytes of decoding hints if direct is true and
// 114 bytes otherwise. Only the packer needs a reverse map of color masks.
func PackSmallHoles(cols []byte, m, k int, direct bool) (*SmallHoles, error) {
	live, index, err := activeMap(cols, m, k, 16, 22)
	size := projectionBytes(m, 17)
	if err != nil || len(live) != 22 || size < 0 {
		return nil, ErrShape
	}
	p := &SmallHoles{h: Holes{m: m, k: k, active: live, data: make([]byte, size), recipes: makeSmallRecipes17(direct)}}
	var tab smallInverse17
	tab.init(direct)
	if direct {
		p.style = byFirst17
	}
	for i := range m {
		mask := 1<<22 - 1
		for _, x := range cols[i*16 : i*16+16] {
			mask &^= 1 << index[x]
		}
		var v int
		if direct {
			v = tab.first(mask)
		} else {
			v = tab.shape(mask)
		}
		off := 17 * i
		b := p.h.data[off>>3:]
		v <<= off & 7
		b[0] |= byte(v)
		b[1], b[2] = byte(v>>8), byte(v>>16)
	}
	return p, nil
}
