package depthplan

import "math/big"

// DepthBound strengthens ExpansionBound with the number of terms
// available in a lightly occupied column. Only the price charged to
// completed work changes. The same A carry allowance remains available.
// See docs/ONE_PRICE.md. Time O(Rows), O(1) working integers.
func (s Shape) DepthBound() *ExpansionBounds { return s.expansionBound(true) }

// At an exposure M+y with q <= M*y, raise the charge to M+T if
// q/(M+y) <= (F-w*(M+T))/(M+T). This leaves enough budget to pay
// a/F for all unfinished left entries. Test at y=T-1 by division,
// avoiding products of three shape parameters.
func (s Shape) threshold() int64 {
	m, w := int64(s.Rows), int64(s.Cols)
	lo, hi := int64(1), m/2
	for lo < hi {
		t := (lo + hi + 1) / 2
		q := m * (t - 1)
		if q+1+(q-1)/(m+t-1) <= s.Words-w*(m+t) {
			lo = t
		} else {
			hi = t - 1
		}
	}
	return lo
}

// Track sum_{t=1..end} t^j * (v(M+t+1)-v(M+t)), j = 0,1,2.
// The outer endpoint only decreases. The inner endpoint min(end,e)
// first increases, then decreases. Total motion is linear.
type moments struct {
	n       int64
	a, b, c big.Int
}

func (z *moments) move(to, m int64, value func(int64) *big.Int) {
	var delta, factor big.Int
	for z.n != to {
		i := z.n
		if z.n < to {
			i++
			z.n++
		} else {
			z.n--
		}
		delta.Set(value(m + i + 1))
		delta.Sub(&delta, value(m+i))
		if z.n < i {
			delta.Neg(&delta)
		}
		z.a.Add(&z.a, &delta)
		factor.SetInt64(i)
		delta.Mul(&delta, &factor)
		z.b.Add(&z.b, &delta)
		delta.Mul(&delta, &factor)
		z.c.Add(&z.c, &delta)
	}
}

type priceLift struct {
	all, first moments
}

// Add the change in the survival function at each threshold. The
// deficit to add is max(0, M(K-e-t)+e^2-(e-t)_+^2) at 1<=t<T.
// Sum the first two terms up to the last positive t. Subtract the
// square only until t=e. The resulting histogram is nonnegative.
func (p *priceLift) add(total *big.Int, m, k, e, end int64, value func(int64) *big.Int) {
	p.all.move(end, m, value)
	p.first.move(min(end, e), m, value)
	var coeff, tmp big.Int
	plus := func(x int64, y *big.Int) {
		coeff.SetInt64(x)
		total.Add(total, tmp.Mul(&coeff, y))
	}
	plus(m*(k-e)+e*e, &p.all.a)
	plus(-m, &p.all.b)
	plus(-e*e, &p.first.a)
	plus(2*e, &p.first.b)
	total.Sub(total, &p.first.c)
}
