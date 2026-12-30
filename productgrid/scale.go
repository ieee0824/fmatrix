package productgrid

import "math/bits"

const limit uint64 = 1 << 63

func mag(x int64) uint64 {
	if x < 0 {
		return -uint64(x)
	}
	return uint64(x)
}

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Compare two unreduced positive ratios without narrowing a product.
func less(a, b, c, d uint64) bool {
	h, l := bits.Mul64(a, d)
	g, m := bits.Mul64(c, b)
	return h < g || h == g && l < m
}

func exactRoot(x uint64) uint64 {
	if x < 2 {
		return x
	}
	r := uint64(1) << ((bits.Len64(x) + 1) / 2)
	for {
		s := (r + x/r) / 2
		if s >= r {
			break
		}
		r = s
	}
	if r*r != x {
		return 0
	}
	return r
}

// sqrt(a*b) can fit even when a*b does not. Removing their gcd
// leaves coprime factors, which must be squares separately.
func rootPair(a, b uint64) uint64 {
	d := gcd(a, b)
	return d * exactRoot(a/d) * exactRoot(b/d)
}

type ratio struct{ p, q uint64 }

func (r *ratio) reduce() {
	g := gcd(r.p, r.q)
	r.p /= g
	r.q /= g
}

func middle(lo, hi ratio) ratio {
	lo.reduce()
	hi.reduce()
	g, h := gcd(lo.p, hi.q), gcd(lo.q, hi.p)
	return ratio{rootPair(lo.p/g, hi.p/h), rootPair(lo.q/h, hi.q/g)}
}

// With complete axes, interchanging the two row symbols in each
// coordinate permutes columns while inverting the unscaled ratios.
// The geometric mean of the two extremes is the relative row scale.
func rowScales(a []int64, n int) []uint64 {
	for _, v := range a[:n] {
		if v == 0 {
			return nil
		}
	}
	r := make([]ratio, n)
	r[0] = ratio{1, 1}
	base := uint64(1)
	for i := 1; i < n; i++ {
		row := a[i*n : (i+1)*n]
		lo := ratio{mag(row[0]), mag(a[0])}
		if lo.p == 0 {
			return nil
		}
		hi := lo
		for j := 1; j < n; j++ {
			p, q := mag(row[j]), mag(a[j])
			if p == 0 {
				return nil
			}
			if less(p, q, lo.p, lo.q) {
				lo = ratio{p, q}
			} else if less(hi.p, hi.q, p, q) {
				hi = ratio{p, q}
			}
		}
		x := middle(lo, hi)
		if x.p == 0 || x.q == 0 {
			return nil
		}
		t := base / gcd(base, x.q)
		if t > limit/x.q {
			return nil
		}
		base = t * x.q
		r[i] = x
	}
	out := make([]uint64, n)
	for i, x := range r {
		t := base / x.q
		if t > (limit/2)/x.p {
			return nil
		}
		out[i] = x.p * t
	}
	return out
}

// Coordinates of both endpoints are now physical row indices. col[i]
// gives the column at the same unknown grid point as row i. No copy
// of the n by n input is needed for the metric or for certification.
type source struct {
	n                  int
	a                  []int64
	rowScale, colScale []uint64
	col                []int
	peak               uint64
}

func normalize(a []int64, n int) *source {
	r := rowScales(a, n)
	if r == nil {
		return nil
	}
	s := &source{n: n, a: a, rowScale: r, colScale: make([]uint64, n), col: make([]int, n)}
	// After removal of primitive row scales each column minimum
	// absorbs the common scalar. Its maximum identifies one row.
	high := make([]uint64, n)
	arg := make([]int, n)
	for j := range n {
		s.colScale[j] = limit
	}
	for i, t := range r {
		for j, w := range a[i*n : (i+1)*n] {
			v := mag(w)
			q := v / t
			if q == 0 || q*t != v {
				return nil
			}
			s.colScale[j] = min(s.colScale[j], q)
			if q > high[j] {
				high[j] = q
				arg[j] = i
			}
		}
	}
	seen := make([]bool, n)
	s.peak = high[0] / s.colScale[0]
	if s.peak < 2 {
		return nil
	}
	for j, c := range s.colScale {
		i := arg[j]
		if seen[i] || high[j]/c != s.peak || high[j]%c != 0 {
			return nil
		}
		s.col[i] = j
		seen[i] = true
	}
	return s
}

// Zero means inconsistent data. A valid result is the product of
// 1+delta for precisely the axes at which the two row labels differ.
func (s *source) distance(i, h int) uint64 {
	j := s.col[h]
	x := mag(s.a[i*s.n+j]) / s.rowScale[i]
	c := s.colScale[j]
	q := x / c
	if q == 0 || q*c != x || s.peak%q != 0 {
		return 0
	}
	return s.peak / q
}
