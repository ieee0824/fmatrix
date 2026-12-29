//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe)

package indexpanel

// Each bit position stores a separate count of pairwise differences.
// Seven planes suffice for at most 127 votes. One row pair votes for
// all columns, including the eight used as observed addresses.
type pairCounts [7]peelMask

func (c *pairCounts) add(a, b peelMask) {
	for j, w := range a {
		carry := w ^ b[j]
		for bit := 0; carry != 0; bit++ {
			v := c[bit][j]
			c[bit][j] = v ^ carry
			carry &= v
		}
	}
}

func (c *pairCounts) atLeast(n int) peelMask {
	r := peelMask{^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0)}
	// A differing high bit decides the comparison. Equal high bits
	// preserve the answer already computed for the low bits.
	for i, column := range c {
		if n&(1<<i) == 0 {
			r[0] |= column[0]
			r[1] |= column[1]
			r[2] |= column[2]
			r[3] |= column[3]
		} else {
			r[0] &= column[0]
			r[1] &= column[1]
			r[2] &= column[2]
			r[3] &= column[3]
		}
	}
	return r
}

type pairLabels struct {
	// basis[i] holds bit i of every estimated column label.
	basis [8]peelMask
	guess [256]byte
}

// The address uses eight consecutive bits, wrapping at k. Keep one
// representative per observed address. Skip missing pairs entirely.
func (p *pairLabels) vote(terms []peelMask, k, first, limit int) bool {
	if len(terms) > 256 || k < 8 || k > 128 || k%8 != 0 || first < 0 || first >= k ||
		limit < 1 || limit > 127 || limit%2 == 0 || len(terms) < 2*limit {
		return false
	}
	word, shift := first>>5, first&31
	other, split := ((first+7)%k)>>5, min(32-shift, k-first)
	var seen [256]uint16
	for i, x := range terms {
		u := byte(x[word]>>shift | x[other]<<split)
		p.guess[i] = u
		if seen[u] == 0 {
			seen[u] = uint16(i + 1)
		}
	}
	for i := range 8 {
		var counts pairCounts
		bit := 1 << i
		used := 0
		for u := 0; u < 256; u = (u + bit + 1) &^ bit {
			a, b := seen[u], seen[u|bit]
			if a == 0 || b == 0 {
				continue
			}
			counts.add(terms[a-1], terms[b-1])
			used++
			if used == limit {
				break
			}
		}
		if used < limit {
			return false
		}
		p.basis[i] = counts.atLeast(limit/2 + 1)
	}
	return true
}
