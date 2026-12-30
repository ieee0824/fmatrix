package main

import "fmatrix/factorgrid"

// Use the same per-input split allowance as the forward and reverse
// level schedules. Include surplus-cost connectors, marking whether
// they fit. No matrix values enter any hierarchy choice.
func (s searchTrial) hierarchy() {
	back := s.backward()
	_, base := mergeCompiled(s.sample, "tree")
	low := base.TransposeStats().Additions
	_, growth, err := factorgrid.CompileMergeGrowth(s.e, s.m, s.k, 4, s.opt)
	die(err)
	d, budget := s.active, growth.Splits
	for _, limit := range []int{2, 3, 4, 8, 0} {
		bound := limit
		if bound == 0 {
			bound = max(2, d)
		}
		x, err := factorgrid.DesignMergeBudget(d, bound, budget)
		die(err)
		check(x.Splits <= budget && x.Cover <= x.Lower+1 && x.Degree <= bound, s.name+" price bracket")
		fast, err := factorgrid.OptimizeMergeSplits(d, bound, x.Lower, 0)
		die(err)
		lower := x.Lower
		if fast.Lower > budget {
			lower++
		}
		chosen := x.Hierarchy
		if fast.Splits <= budget && (fast.Cover < x.Cover || fast.Cover == x.Cover && fast.Splits <= x.Splits) {
			chosen = fast.Hierarchy
		}
		emit := func(name string, h factorgrid.MergeHierarchy, pieces, height int) int {
			p, z, err := factorgrid.CompileMergeHierarchy(s.e, s.m, s.k, h, s.opt)
			die(err)
			add := s.verify(p)
			rev := p.TransposeStats().Additions
			fits := z.Splits <= budget && z.Width <= bound
			check(z.Active == d && z.Cost == add && z.Rows <= len(s.e) && z.Symbols <= 2*len(s.e), s.name+" hierarchy work")
			check(rev-low == add-s.best.adds && rev <= low*z.Cover && (!fits || lower <= z.Cover), s.name+" hierarchy ratio")
			for _, q := range back {
				q.method(s.name, plan{mul: p.MulTranspose, fixed: true, words: p.WorkLen()})
			}
			s.record(limit, budget, name, x.Lower, x.Cover, fast.PriceLower, fast.Lower, fast.Splits, fast.Exact(), lower,
				fits, z.Cover, height, pieces, z.Width, z.Splits, z.Rows, z.Symbols, add, low, rev, s.best.muls, p.RetainedBytes(), 8*p.WorkLen())
			return add
		}
		_, a, err := factorgrid.RejoinMergeHierarchy(d, x.Hierarchy, factorgrid.MergeJoinMinimax)
		die(err)
		emit("design", x.Hierarchy, a.Pieces, a.BeforeHeight)
		best := -1
		for i, mode := range []factorgrid.MergeJoin{
			factorgrid.MergeJoinFlat, factorgrid.MergeJoinEnds, factorgrid.MergeJoinLeft,
			factorgrid.MergeJoinBalanced, factorgrid.MergeJoinMinimax,
		} {
			h, z, err := factorgrid.RejoinMergeHierarchy(d, chosen, mode)
			die(err)
			name := []string{"flat", "ends", "left", "balanced", "minimax"}[i]
			if i == 0 {
				emit("priced", chosen, z.Pieces, z.BeforeHeight)
			}
			add := emit(name, h, z.Pieces, z.Height)
			if i == 0 {
				best = add
			}
			check(best <= add && z.Cover <= z.BeforeCover, s.name+" connector refinement")
			if i >= 2 {
				check(z.Splits <= budget && z.Width <= bound, s.name+" binary connector")
			}
		}
	}
}
