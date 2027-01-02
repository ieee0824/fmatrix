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
	Threshold     int // T=1 for the original price, T>=1 for DepthBound
}

// ExpansionBound takes O(Rows) operations on bounded integers and O(1)
// working integers. All intermediate shape products fit in int64.
func (s Shape) ExpansionBound() *ExpansionBounds { return s.expansionBound(false) }

func (s Shape) expansionBound(lift bool) *ExpansionBounds {
	if !s.possible() || s.Rows < 2 {
		return nil
	}
	m, w, k := int64(s.Rows), int64(s.Cols), int64(s.Inner)
	f := s.Words
	if f < 2*m*w {
		return nil
	}
	limit := min(m/2, k)
	var scale, tmp, den, inv big.Int
	scale.Lsh(big.NewInt(1), 96)
	value := func(x int64) *big.Int {
		den.SetInt64(f - x*w)
		return inv.Quo(&scale, &den)
	}
	var capPrice, next, step, pre big.Int
	// Each A entry carried past a call provides at least 1/F in
	// slack, enough to cover one missing count at every threshold
	// above M when prices are capped at g(M)+1/F.
	capPrice.Set(value(m))
	capPrice.Add(&capPrice, value(0))
	capped := func(v *big.Int) *big.Int {
		if v.Cmp(&capPrice) > 0 {
			return &capPrice
		}
		return v
	}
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
	// over i=1..e, for both ordinary and capped prices.
	type tail struct{ sum, weighted big.Int }
	add := func(a *tail, h *big.Int) {
		plus(&a.weighted, 2, &a.sum)
		a.weighted.Add(&a.weighted, h)
		a.sum.Add(&a.sum, h)
	}
	var wide, anyCol tail
	var lowW, lowA, a, b big.Int
	out := &ExpansionBounds{Threshold: 1}
	if lift {
		out.Threshold = int(s.threshold())
	}
	end := int64(out.Threshold - 1)
	var fullLift, anyLift priceLift
	limited := func(j int64) *big.Int { return capped(value(j)) }
	for e := int64(0); e <= limit; e++ {
		if e > 0 {
			prefix(e - 1)
			h := value(m + e)
			add(&wide, h)
			add(&anyCol, capped(h))
		}
		a.Add(&pre, &wide.weighted)
		plus(&a, m*(k-e), &next)
		b.Add(&pre, &anyCol.weighted)
		plus(&b, m*(k-e), capped(&next))
		if lift {
			for end > 0 {
				u := max(int64(0), e-end)
				if m*(k-e-end)+e*e > u*u {
					break
				}
				end--
			}
			fullLift.add(&a, m, k, e, end, value)
			anyLift.add(&b, m, k, e, end, limited)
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
