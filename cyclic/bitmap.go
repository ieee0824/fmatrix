package cyclic

import "math/bits"

// BitmapLen reports the number of uint32 scratch words for fast
// detection, including one sentinel word. Invalid lengths give zero.
func BitmapLen(k int) int {
	if !dimension(k) {
		return 0
	}
	return (k-1)/32 + 2
}

// bitmap encodes one signal, choosing its minority class for set
// bits. In addition to its size u return the number of one-runs on
// the circle. It needs only a single pass over the source.
func bitmap(src []int32, k, stride int, work []uint32) (x Pulse, runs int, ok bool) {
	first := src[0]
	i := 1
	var other int32
	for i < k {
		other = src[i*stride]
		if other != first {
			break
		}
		i++
	}
	if i == k {
		return Pulse{Inside: first, Outside: first}, 0, true
	}
	seed := uint32(1) << uint(i&31)
	clear(work[:i/32])
	var bad, carry uint32
	u := 0
	for i < k {
		at := i / 32
		rem := min(k-i, 32-i%32)
		mask := seed
		stop := i + rem
		if seed != 0 {
			i++
			seed = 0
		}
		for ; i < stop; i++ {
			v := src[i*stride]
			if v != first {
				mask |= 1 << uint(i&31)
				bad |= uint32(v ^ other)
			}
		}
		if bad != 0 {
			return Pulse{}, 0, false
		}
		work[at] = mask
		u += bits.OnesCount32(mask)
		// The first bit is zero, so a circular transition into
		// the first element cannot add a run of ones.
		runs += bits.OnesCount32(mask &^ (mask<<1 | carry))
		carry = mask >> 31
	}
	last := (k - 1) / 32
	work[last+1] = 0
	if u > k-u {
		u = k - u
		for j := 0; j <= last; j++ {
			work[j] = ^work[j]
		}
		work[last] &= ^uint32(0) >> uint(31-((k-1)&31))
		first, other = other, first
	}
	return Pulse{Width: int32(u), Inside: other, Outside: first}, runs, true
}

// Extract 32 bits in increasing signal order. The extra word in work
// makes a read straddling the end safe. The caller masks the suffix.
func part(work []uint32, at int) uint32 {
	i, s := at>>5, uint(at&31)
	return work[i]>>s | work[i+1]<<(32-s)
}

// Between two ranges of the same length count positions where the
// first is set and the second clear. Also remember one such position.
// When expecting a unique start, stop on the second mismatch.
func lost(work []uint32, i, j, length int, unique bool) (total, start int) {
	for length > 0 {
		mask := part(work, i) &^ part(work, j)
		if length < 32 {
			mask &= (1 << uint(length)) - 1
		}
		if mask != 0 {
			start = i + bits.TrailingZeros32(mask)
			total += bits.OnesCount32(mask)
			if unique && total > 1 {
				return
			}
		}
		length -= 32
		if length > 0 {
			i += 32
			j += 32
		}
	}
	return
}

func periodic(work []uint32, k, p int) bool {
	for i := 0; i < k-p; {
		x := work[i>>5] ^ part(work, i+p)
		if k-p-i < 32 {
			x &= (1 << uint(k-p-i)) - 1
		}
		if x != 0 {
			return false
		}
		if k-p-i <= 32 {
			break
		}
		i += 32
	}
	return true
}

// If no hits are adjacent, use another displacement that brings
// together a pair of hits. At most one full overlap count is needed.
func sparseStep(work []uint32, k, u int) uint32 {
	first := -1
	for at, word := range work[:(k-1)/32+1] {
		for word != 0 {
			i := at*32 + bits.TrailingZeros32(word)
			word &= word - 1
			if first < 0 {
				first = i
				continue
			}
			h := i - first
			if gcd(uint32(h), uint32(k)) != 1 {
				continue
			}
			a, _ := lost(work, 0, h, k-h, false)
			b, _ := lost(work, k-h, 0, h, false)
			_, inv := reduction(uint32(h), uint32(k))
			return productMod(uint32(a+b), inv, uint32(k))
		}
	}
	if k%u != 0 {
		return 0
	}
	return uint32(u)
}

func detectBits(src []int32, k, stride int, work []uint32) (Pulse, bool) {
	x, runs, ok := bitmap(src, k, stride, work)
	if !ok || x.Width == 0 {
		return x, ok
	}
	a := uint32(runs)
	if runs == int(x.Width) {
		a = sparseStep(work, k, int(x.Width))
		if a == 0 {
			return Pulse{}, false
		}
	}
	m := uint32(k)
	g, s := reduction(a, m)
	p, d := int(m/g), int(s)
	if d == 0 || uint32(x.Width)%g != 0 || g != 1 && !periodic(work, k, p) {
		return Pulse{}, false
	}
	// Check exactly one entering edge in the inferred permutation
	// of the fundamental period. The two spans implement wraparound.
	n, i := lost(work, d, 0, p-d, true)
	if n > 1 {
		return Pulse{}, false
	}
	r, j := lost(work, 0, p-d, d, true)
	if n+r != 1 {
		return Pulse{}, false
	}
	if r != 0 {
		i = j
	}
	x.Step = int32(a)
	x.Offset = int32(negative(productMod(a, uint32(i), m), m))
	return x, true
}
