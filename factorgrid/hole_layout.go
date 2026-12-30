package factorgrid

import "math/bits"

// In the mask of requested degrees bit i selects degree i.
// The a-layer side is data. The other side
// occupies work[:values], in decreasing degree and colex within a degree.
// The rest of work is scratch. The slices must not overlap.
type holeLayout struct {
	k, a, n                int
	lo, u                  int
	values, spare, control int
	mask                   uint64 // nonidentity degrees only
	identity, preserve     bool
	downAdds, upAdds       int
}

func (p holeLayout) work() int { return p.values + p.spare + p.control }

// The same weight and byte bounds as degreeBand apply. No labels or
// schedules are retained. The transpose can also preserve the band.
func planHoleLayout(k, a int, degrees uint64, preserve bool) (holeLayout, bool) {
	if k < 0 || a < 1 || degrees == 0 || a > k/2 || a > bits.UintSize/2 || degrees>>(a+1) != 0 {
		return holeLayout{}, false
	}
	n, ok := bandChoose(k, a)
	if !ok {
		return holeLayout{}, false
	}
	id := uint64(1) << a
	active := degrees &^ id
	p := holeLayout{
		k: k, a: a, n: n, mask: active,
		lo: bits.TrailingZeros64(active), u: bits.Len64(active) - 1,
		identity: degrees&id != 0, preserve: preserve,
	}
	if p.u > 0 {
		p.control = 3*(a+1) + 2*(p.u+1)
	}
	limit := int(^uint(0)>>1)/8 - p.control
	for t := 0; t <= a; t++ {
		if degrees>>t&1 == 0 {
			continue
		}
		z, ok := bandChoose(k, t)
		if !ok || z > limit-p.values {
			return holeLayout{}, false
		}
		p.values += z
	}
	// For each nonidentity i, j is the next requested degree or a.
	// Summing the private slots for d=2..j-i telescopes. In read-only
	// mode every genuine successor j also needs the d=j-i left edge.
	for m := active; m != 0; m &= m - 1 {
		i := bits.TrailingZeros64(m)
		j := min(a, bits.TrailingZeros64(m&(m-1)))
		first, ok1 := bandChoose(k-1, i)
		last, ok2 := bandChoose(k-(j-i), i)
		if !ok1 || !ok2 {
			return holeLayout{}, false
		}
		extra := first - last
		if preserve && j < a {
			extra = first
		}
		if extra > limit-p.values-p.spare {
			return holeLayout{}, false
		}
		p.spare += extra
	}
	p.downAdds, ok = holeAdditions(k, a, degrees)
	if !ok || p.values > n && p.downAdds > maxBandInt-(p.values-n) {
		return holeLayout{}, false
	}
	p.upAdds = p.downAdds + (p.values - n)
	return p, p.upAdds >= 0
}

// An addition into a q-set survives when some requested degree
// lies in [t,q], t the number of that set's elements below the
// deleted point. For fixed q it suffices to know the largest
// requested degree i<=q. Select q+1 points. If v lie before the
// (a-q)-th unselected point, t can run from v through i.
// The two factors below count choices before and after that point.
// The outer loop is over a, even for a very large ground set.
func holeAdditions(k, a int, degrees uint64) (int, bool) {
	return holeRange(k, a, degrees, 0, a)
}

// Restrict the destinations of additions to sizes [lo,hi).
func holeRange(k, a int, degrees uint64, lo, hi int) (int, bool) {
	total := 0
	for q := lo; q < min(a, hi); q++ {
		i := bits.Len64(degrees&((uint64(1)<<(q+1))-1)) - 1
		if i < 0 {
			continue
		}
		before := int64(1)
		next, ok := bandChoose(k-a+q, q+1)
		if !ok {
			return 0, false
		}
		after := int64(next)
		for v := 0; v <= i; v++ {
			// before*after <= C(k,q+1) <= the checked root order.
			ways := int(before * after)
			if ways > (maxBandInt-total)/(i-v+1) {
				return 0, false
			}
			total += ways * (i - v + 1)
			if v == i {
				break
			}
			before = holeExactRatio(before, a-q+v, v+1)
			after = holeExactRatio(after, q+1-v, k-a+q-v)
		}
	}
	return total, true
}

// Calls only use positive divisors and exact quotients <= C(k,a).
func holeExactRatio(x int64, numerator, denominator int) int64 {
	h, l := bits.Mul(uint(x), uint(numerator))
	q, _ := bits.Div(h, l, uint(denominator))
	return int64(q)
}
