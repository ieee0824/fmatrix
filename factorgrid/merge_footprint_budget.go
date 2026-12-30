package factorgrid

import "math/bits"

// Sweep from one endpoint, pinning its choice if requested. With a
// selection cap, entry j means at most j coupled peaks selected. With
// an omission requirement, it means at least j of them omitted.
// Only front[out] and front[2] are touched.
func (s *footprintPlan) sweep(start, stride, count, first, limit, out int) {
	prev, now := s.front[2][:limit+1], s.front[out][:limit+1]
	if count%2 == 0 {
		prev, now = now, prev
	}
	for j := range prev {
		prev[j] = footprintLayer{}
		if j == 0 || !s.miss {
			prev[j][0].mask = 1
		}
	}
	p := -1
	for t := 0; t < count; t++ {
		i := start + stride*t
		c := s.b.cap[i]
		_, linked := footprintPeak(s.b.cap, i)
		for j := range now {
			var next footprintLayer
			if t != 0 || first != 1 {
				h := j
				if linked && s.miss && h > 0 {
					h--
				}
				next[0] = s.step(prev[h], p, c, 0)
			}
			if (c == 0 || linked) && (t != 0 || first != 0) {
				h := j
				if linked && !s.miss {
					h--
				}
				if h >= 0 {
					next[1] = s.step(prev[h], p, c, 1)
				}
			}
			now[j] = next
		}
		prev, now, p = now, prev, c
	}
}

// Match a prefix to a suffix of a given total price. Their two costs
// cannot be 64 or more above the sum of their minima: that would also
// exceed the admissible slack for the parent. Find complementary set
// bits at offsets d and slack-d in one intersection.
func footprintJoin(x, y byteRunMask, total int64) (int64, bool) {
	gap := total - x.g - y.g
	if gap < 0 || gap >= 64 {
		return 0, false
	}
	m := x.mask & (bits.Reverse64(y.mask) >> (63 - gap))
	return x.g + int64(bits.TrailingZeros64(m)), m != 0
}

// Split both the interval and its resource requirement, discarding
// the frontiers before descending. A zero limit means no optional
// peaks in cap mode, or unrestricted choices in omission mode.
func (s *footprintPlan) trace(lo, hi, first, last, limit int, target int64) {
	if limit == 0 || hi-lo == 1 {
		// For a singleton the price determines the choice.
		s.simple(lo, hi, first, last, s.miss || hi-lo == 1, target)
		return
	}
	mid := lo + (hi-lo)/2
	s.sweep(lo, 1, mid-lo, first, limit, 0)
	s.sweep(hi-1, -1, hi-mid, last, limit, 1)
	for j := 0; j <= limit; j++ {
		for a, x := range s.front[0][j] {
			for b, y := range s.front[1][limit-j] {
				total := target
				if runArity(s.b.cap[mid-1], a) != runArity(s.b.cap[mid], b) {
					total -= 64
				}
				if left, ok := footprintJoin(x, y, total); ok {
					s.trace(lo, mid, first, a, j, left)
					s.trace(mid, hi, b, last, limit-j, total-left)
					return
				}
			}
		}
	}
	panic("run footprint: missing resource split")
}
