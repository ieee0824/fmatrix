package factorgrid

// MergeBandStats counts additions in the direction of Mul. Mandatory
// counts pair types. Lower and Upper bound the best ordered tree using
// clipped and extended intervals. Actual costs are computed after
// reconstruction, for the low, high, combined, balanced and exact-block trees in
// that order. A cost of -1 means that candidate exceeded Gates.
type MergeBandStats struct {
	Active, Width           int
	Mandatory, Lower, Upper int
	Costs                   [5]int
}

// CompileMergeBand approximates only the choice of ordered tree. The
// product is exact. With k active leaves, b=min(width,k), s=len(terms),
// time is O(m+n+s+k*b²), space O(m+n+s+k*b). Checks charges m+n+s+k*b².
// Width must be at least two. A plan with Stats().Additions == Lower is
// optimal in the chosen ordered model. Upper is also achievable, though
// gates can limit what is emitted. With q=ceil(k/(b+1)) >= 1, the
// fifth candidate costs at most 1+ceil(log2 q) times the optimum.
// See CompileMergeSparse for term rules.
func CompileMergeBand(terms []MergeTerm, m, n, width int, opt MergeSearchOptions) (*MergeTree, MergeBandStats, error) {
	var z MergeBandStats
	if width < 2 {
		return nil, z, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, z, err
	}
	d, b := s.k, min(width, s.k)
	if d < 2 {
		p, e := s.build(mergeMax{})
		if e != nil {
			return nil, z, e
		}
		v := p.changeInAdds()
		z.Mandatory, z.Lower, z.Upper = v, v, v
		for i := range z.Costs {
			z.Costs[i] = v
		}
		return p, z, nil
	}
	// Divide before comparing with the last factor. The array guard
	// also keeps band offsets and byte counts safe on 32-bit systems.
	cells := uint64(d) * uint64(b)
	if !mergeBandPriceFits(d, s.r, b, len(s.core)) || cells > s.room/uint64(b) {
		return nil, z, ErrMergeLimit
	}
	a := newBandLocal(d, b)
	prices := mergeBandPrices(d, s.r, b, s.core, a.put)
	z.Active, z.Width = d, b
	z.Mandatory = prices.base
	var best *MergeTree
	attempt := func(i int, depth mergeMax) {
		p, e := s.build(depth)
		if e != nil {
			z.Costs[i] = -1
			return
		}
		z.Costs[i] = p.Stats().Additions
		if best == nil || p.program.adds < best.program.adds ||
			p.program.adds == best.program.adds && p.WorkLen() < best.WorkLen() {
			best = p
		}
	}
	for i, w := range []bandWeights{{1, 0}, {0, 1}, {1, 1}} {
		v, order := a.best(w, prices.price)
		// The chain aligned with the left endpoint has its true price
		// under both objectives, so each minimum is at most s.
		switch i {
		case 0:
			z.Lower = z.Mandatory + int(v)
		case 1:
			z.Upper = z.Mandatory + int(v)
		}
		attempt(i, newMergeMax(order))
	}
	attempt(3, splitDepth(d, MergeBalanced, nil))
	attempt(4, newMergeMax(a.blocks(prices.price)))
	if best == nil {
		return nil, MergeBandStats{}, ErrMergeLimit
	}
	delta := best.changeInAdds()
	z.Mandatory += delta
	z.Lower += delta
	z.Upper += delta
	return best, z, nil
}
