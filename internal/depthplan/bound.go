package depthplan

import "math/big"

// Bound returns a strict rational lower bound on the call count, for
// arbitrary rectangles, orders and depth subsets. Columns must be
// the shorter side and at least half of Words must remain after all
// output locations have been touched. A nil result is inconclusive.
// See docs/DEPTH_STRIPS.md for the telescoping potential.
func (s Shape) Bound() *big.Rat {
	if !s.possible() || s.Rows < s.Cols {
		return nil
	}
	m, l := int64(s.Rows), int64(s.Cols)
	f := s.Words
	spare := f - m*l
	if spare < m*l {
		return nil
	}
	// The first 18 positive terms of log(f/spare), with
	// w=(f-spare)/(f+spare) <= 1/3. Dropping the rest is strict.
	den := new(big.Int).Add(big.NewInt(f), big.NewInt(spare))
	w := new(big.Rat).SetFrac(big.NewInt(m*l), den)
	sq := new(big.Rat).Mul(w, w)
	term := new(big.Rat).Set(w)
	sum := new(big.Rat)
	for i := int64(1); i <= 35; i += 2 {
		sum.Add(sum, new(big.Rat).Mul(term, big.NewRat(2, i)))
		term.Mul(term, sq)
	}
	// Round sqrt(2*l*l/spare) down, sqrt(2*l*l/f) up.
	scale := new(big.Int).Lsh(big.NewInt(1), 64)
	root := func(x int64) *big.Int {
		n := new(big.Int).Mul(scale, scale)
		n.Mul(n, big.NewInt(2*l*l))
		n.Quo(n, big.NewInt(x))
		return n.Sqrt(n)
	}
	gap := new(big.Int).Sub(root(spare), root(f))
	gap.Sub(gap, big.NewInt(1))
	sum.Add(sum, new(big.Rat).SetFrac(gap.Lsh(gap, 1), scale))
	diff := new(big.Rat).Sub(big.NewRat(l*l, spare), big.NewRat(l*l, f))
	sum.Add(sum, diff.Mul(diff, big.NewRat(5, 6)))
	return sum.Mul(sum, big.NewRat(int64(s.Inner), l))
}

// Certified tests whether the bound excludes every smaller integer
// count. The caller must also exhibit a feasible schedule.
func (s Shape) Certified(calls int) bool {
	if calls < 1 {
		return false
	}
	bound := s.Bound()
	return bound != nil && bound.Cmp(big.NewRat(int64(calls-1), 1)) >= 0
}
