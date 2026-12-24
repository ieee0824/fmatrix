package corner

import "math/bits"

// All values beyond limit certify the same thing: this candidate alone
// cannot justify narrowing. limit is at most 2^62, so sums of two such
// candidates and comparisons before the final division are safe.
func mulLimit(a, b, limit uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi != 0 {
		return limit
	}
	return min(lo, limit)
}

// entries are sorted by owner then coordinate. Since the product was
// checked and the opposite input is nonempty, each signal has absolute
// area <= MaxInt64. For a dense Pack this follows from the separate
// (2^32-1)*(2^31-1) bound on row/column differences.
func scaledAreas(entries []Entry, k int, shifts []uint8, base int) peak {
	var largest peak
	for len(entries) != 0 {
		id := entries[0].Row
		var scale uint8
		if shifts != nil {
			scale = shifts[base+int(id)]
		}
		var value int64
		var sum peak
		for len(entries) > 0 && entries[0].Row == id {
			e := entries[0]
			entries = entries[1:]
			end := int32(k)
			if len(entries) > 0 && entries[0].Row == id {
				end = entries[0].Col
			}
			value += e.Value >> scale
			width := uint64(end - e.Col)
			if value > 0 {
				sum.positive += uint64(value) * width
			} else {
				sum.negative += uint64(-value) * width
			}
		}
		largest.positive = max(largest.positive, sum.positive)
		largest.negative = max(largest.negative, sum.negative)
	}
	return largest
}

func scaledBounds(a, b *Matrix, ev []change, shifts []uint8, d uint8) (uint64, uint64) {
	var x, y peak
	for i := range ev {
		e := &ev[i]
		if e.owner < a.m+2 {
			x.add(e.value)
		} else {
			y.add(e.value)
		}
	}
	limit := wordLimit << d
	mul := func(u, v uint64) uint64 { return mulLimit(u, v, limit) }
	lo := mul(uint64(a.n), max(mul(x.negative, y.positive), mul(x.positive, y.negative)))
	hi := mul(uint64(a.n), max(mul(x.positive, y.positive), mul(x.negative, y.negative)))
	if lo>>d+hi>>d >= 1<<16 {
		u := scaledAreas(a.data, a.n, shifts, 2)
		v := scaledAreas(timeOrder(b.data, b.n), a.n, shifts, 2+a.m)
		lo = min(lo, mul(u.negative, y.positive)+mul(u.positive, y.negative),
			mul(v.negative, x.positive)+mul(v.positive, x.negative))
		hi = min(hi, mul(u.positive, y.positive)+mul(u.negative, y.negative),
			mul(v.positive, x.positive)+mul(v.negative, x.negative))
	}
	// The inner product of the normalized signals is divisible by 2^d.
	// Round both magnitudes down only after all terms have been added.
	return lo >> d, hi >> d
}
