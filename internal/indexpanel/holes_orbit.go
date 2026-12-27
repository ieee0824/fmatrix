//go:build !armprobe || widthprobe

package indexpanel

import "math/bits"

// The 18-bit palette has two overlapping nine-bit windows, with a
// physical start of 339 for the right one. One harmless recipe at the
// very end rounds the table to an even number of six-byte records.
func windows18(c *holeCodes) []uint16 {
	out := make([]uint16, 848)
	color := func(x int) int {
		if x >= 16 {
			x--
		}
		return x / 3
	}
	next := [4]int{0, 0, 512, 339}
	for z := 2; z < 22; z++ {
		for y := 1; y < z; y++ {
			for x := 0; x < y; x++ {
				a, b, d := color(x), color(y), color(z)
				j := a + b*(b+1)/2 + d*(d+1)*(d+2)/6
				mask := uint64(1) << (j & 63)
				side := 0
				if leftWindow18[j>>6]&mask != 0 {
					side++
				}
				if rightWindow18[j>>6]&mask != 0 {
					side += 2
				}
				if side != 0 {
					key := holeKey(x, y, z)
					i := next[side]
					out[i] = key
					c.index[key] = uint16(i + 1)
					next[side]++
				}
			}
		}
	}
	out[847] = holeKey(noPoint, noPoint, noPoint)
	if next != [4]int{0, 339, 847, 512} {
		panic("fixed nine-bit windows")
	}
	return out
}

// The first atom is normalized into sector zero. The number of
// distinct first atoms in a sector is 76; its sign is in the row.
// Only used while packing; the product needs just orbitWords.
type orbitInverse [38][836]uint16

func (r *orbitInverse) tables(c *holeCodes) []uint16 {
	out := make([]uint16, 836)
	add := func(id int, x uint32) {
		var h [3]int
		for i := range h {
			h[i] = bits.TrailingZeros32(x)
			x &= x - 1
		}
		key := holeKey(h[0], h[1], h[2])
		out[id] = key
		c.index[key] = uint16(id + 1)
	}
	for a := 0; a < 11; a++ {
		for gap := 0; gap < 10; gap++ {
			d := (a + gap + 1) % 11
			for hi := 0; hi < 2; hi++ {
				add(76*a+2*gap+hi, 2049<<d|1<<(a+hi*11))
			}
		}
		for t, pair := range [7][2]int{{1, 2}, {1, 3}, {2, 3}, {1, 4}, {2, 4}, {1, 5}, {2, 5}} {
			for z := 0; z < 8; z++ {
				x := uint32(1) << (a + 11*(z&1))
				x |= 1 << ((a+pair[0])%11 + 11*(z>>1&1))
				x |= 1 << ((a+pair[1])%11 + 11*(z>>2))
				add(76*a+20+8*t+z, x)
			}
		}
	}
	for i, x := range orbitWords {
		for j := 0; j < 8; j++ {
			r[x&63][(int(x>>6)+j)%836] = uint16(1 + i*8 + j)
		}
	}
	return out
}

func (r *orbitInverse) find(a, b int) (int, bool) {
	phase := a / 76
	first := a - phase*76
	v := b - phase*76
	if v < 0 {
		v += 836
	}
	at := int(r[first>>1][v]) - 1
	if at < 0 {
		return 0, false
	}
	return phase<<13 | at<<1 | first&1, true
}

func orbitRow(word int) (int, int) {
	desc := int(orbitWords[word>>4&511])
	base := 76 * (word >> 13 & 15)
	a := base + 2*(desc&63) + word&1
	b := base + (desc >> 6) + (word >> 1 & 7)
	if b >= 836 {
		b -= 836
	}
	return a, b
}
