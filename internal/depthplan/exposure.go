package depthplan

import "math/big"

// ExpansionBounds lower-bounds the number of product calls when every
// A and B entry is expanded once. Wide allows any row and depth subsets
// but all columns per call. Any allows arbitrary column subsets too.
// These are NOT lower bounds if a discarded operand may be re-expanded.
// Compact sums already touched must stay resident until the end.
//
// Charge each (row,depth) pair at the call that finishes its last column.
// With t exposed rows plus live right terms in the least occupied column,
// at most Words-t*Cols pairs can finish. See docs/ONE_READ.md. The
// relaxation is minimized over all crossing counts e. Every reciprocal
// is rounded down with 96 fractional bits before summing a nonnegative
// histogram. Return nil outside the domain F >= 2 M w, M >= 2.
type ExpansionBounds struct {
	Wide, Any     *big.Rat
	WideAt, AnyAt int
}

// ExpansionBound takes O(Rows) operations on bounded integers and O(1)
// working integers. All intermediate shape products fit in int64.
func (s Shape) ExpansionBound() *ExpansionBounds {
	if !s.possible() || s.Rows < 2 {
		return nil
	}
	m, w, k := int64(s.Rows), int64(s.Cols), int64(s.Inner)
	f := s.Words
	if f < 2*m*w {
		return nil
	}
	slack := f - m*w
	limit := min(m/2, k)
	var scale, tmp, den, inv big.Int
	scale.Lsh(big.NewInt(1), 96)
	value := func(x int64) *big.Int {
		den.SetInt64(f - x*w)
		return inv.Quo(&scale, &den)
	}
	var base, next, step, pre big.Int
	base.Set(value(m))
	next.Set(value(m + 1))
	for j := int64(2); j <= m; j++ {
		step.Add(&step, value(j))
	}
	// The low-exposure rectangle grows by one job at each
	// level 2e+2 through M on incrementing e.
	prefix := func(e int64) {
		pre.Add(&pre, &step)
		for j := 2*e + 2; j <= min(m, 2*e+3); j++ {
			step.Sub(&step, value(j))
		}
	}
	// Add a nonnegative multiple with reusable scratch.
	var count big.Int
	plus := func(v *big.Int, x int64, r *big.Int) {
		count.SetInt64(x)
		v.Add(v, tmp.Mul(&count, r))
	}
	// sum h(i) and sum (2(z-i)+1)*h(i) for h(i)=g(M+i)
	// over i=1..z. z=e for Wide and max(e-root,0) for Any.
	type tail struct{ sum, weighted big.Int }
	add := func(a *tail, z int64) *big.Int {
		h := value(m + z)
		plus(&a.weighted, 2, &a.sum)
		a.weighted.Add(&a.weighted, h)
		a.sum.Add(&a.sum, h)
		return h
	}
	root := new(big.Int).Sqrt(big.NewInt(slack)).Int64()
	residue := slack - root*root
	var wide, anyCol tail
	var lowW, lowA, a, b big.Int
	out := new(ExpansionBounds)
	for e := int64(0); e <= limit; e++ {
		if e > 0 {
			prefix(e - 1)
			add(&wide, e)
		}
		a.Add(&pre, &wide.weighted)
		plus(&a, m*(k-e), &next)
		b.Set(&pre)
		q := max(int64(0), e*e-slack)
		plus(&b, m*k-e*(m-e)-q, &base)
		if e > root {
			h := add(&anyCol, e-root)
			b.Add(&b, &anyCol.weighted)
			plus(&b, 2*root, &anyCol.sum)
			// The last coefficient is 1+2*root-residue >= 1.
			plus(&b, -residue, h)
		}
		if e == 0 || a.Cmp(&lowW) < 0 {
			lowW.Set(&a)
			out.WideAt = int(e)
		}
		if e == 0 || b.Cmp(&lowA) < 0 {
			lowA.Set(&b)
			out.AnyAt = int(e)
		}
	}
	out.Wide = new(big.Rat).SetFrac(&lowW, &scale)
	out.Any = new(big.Rat).SetFrac(&lowA, &scale)
	return out
}
