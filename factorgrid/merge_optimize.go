package factorgrid

// MergeDesignSearch reports the exact optimum. Quotients counts
// groups of equivalent widths tried in the integer-score pass and
// Updates includes its score comparisons. Prefixes counts nodes
// reached in the subsequent search. Pruned is the subset discarded
// by the unconstrained top group bound. Transitions is the number
// of widths tried in that search, including unsuccessful attempts.
type MergeDesignSearch struct {
	MergeDesign
	Quotients, Updates                         uint64
	Prefixes, Pruned, Transitions, Completions uint64
}

type levelOptimizer struct {
	planner levelPlanner
	result  MergeDesignSearch
	path    []int
	cap     uint64
}

// Removing all upper grouping constraints can only improve the
// optimum for every matrix. An unrestricted root above this prefix
// therefore lower bounds every completion's worst ratio, even if
// that root's cubic split count exceeds the budget.
func (a *levelOptimizer) visit(m, left int, x levelExposure, bill uint64) bool {
	z, p := &a.result, &a.planner
	z.Prefixes++
	price := levelFraction{1, 1}
	if m != p.d {
		price = x.root(m)
	}
	best := levelFraction{z.Num, z.Den}
	if best.r != 0 && (best.less(price) || !price.less(best) && bill+uint64(m-1) >= z.Splits) {
		z.Pruned++
		return true
	}
	for b := 2; b <= m && uint64(b)*uint64(b) <= uint64(linearMax); b++ {
		if z.Transitions == a.cap {
			return false
		}
		z.Transitions++
		n := 1 + (m-1)/b
		cost := bill + levelCost(m, b)
		if cost+uint64(n-1) > p.limit {
			break
		}
		j := left - levelWeight(m == p.d, m, b)
		if j < 0 {
			continue
		}
		suffix := p.minimum(n)
		if j >= len(suffix) || suffix[j].b == 0 || cost+suffix[j].fee > p.limit {
			continue
		}
		if n == 1 {
			z.Completions++
			best = levelFraction{z.Num, z.Den}
			if best.r == 0 || price.less(best) || !best.less(price) && cost < z.Splits {
				z.Splits, z.Num, z.Den = cost, price.n, price.r
				z.Degrees = append(append(z.Degrees[:0], a.path...), b)
			}
			break
		}
		y := x
		if m != p.d {
			y = x.join(b, 1+(m-1)%b)
		}
		a.path = append(a.path, b)
		if !a.visit(n, j, y, cost) {
			return false
		}
		a.path = a.path[:len(a.path)-1]
	}
	return true
}

// OptimizeMergeSchedule minimizes the sharp ratio among all schedules
// within the split and local table limits. Among equal ratios it
// minimizes Splits. The additional search after the integer pass is
// limited to checks width trials (default 2^26). On exhaustion,
// ErrMergeLimit carries no optimality claim. The search can take
// longer than RefineMergeSchedule, but stores just one pending path.
func OptimizeMergeSchedule(active int, splits, checks uint64) (MergeDesignSearch, error) {
	var empty MergeDesignSearch
	d := active
	if d < 0 || d > linearMax {
		return empty, ErrShape
	}
	if d < 2 {
		return MergeDesignSearch{MergeDesign: designFromWidths(d, nil, 0)}, nil
	}
	if splits < uint64(d-1) {
		return empty, ErrMergeLimit
	}
	if checks == 0 {
		checks = 1 << 26
	}
	a := levelOptimizer{planner: newLevelPlanner(d, splits), cap: checks}
	pre := a.planner.minimum(d)
	k := 1
	for pre[k].b == 0 {
		k++
	}
	if !a.visit(d, k, firstExposure(), 0) {
		return empty, ErrMergeLimit
	}
	if a.result.Den == 0 {
		panic("no feasible optimum")
	}
	a.result.Active = d
	a.result.Quotients, a.result.Updates = a.planner.groups, a.planner.updates
	return a.result, nil
}
