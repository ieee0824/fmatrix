package factorgrid

import "math/bits"

// MergeSplitDesign brackets the minimum split count under a prescribed
// worst reverse ratio and a degree limit. Cover is the realized ratio,
// possibly below the requested one. Lower and Splits are rigorous even
// if the optional residue search was skipped or did not recover a tree.
type MergeSplitDesign struct {
	Hierarchy                 MergeHierarchy
	Cover, Degree             int
	Splits, Lower, PriceLower uint64
	// Num/Den is the supporting price, if computed. Modulus is the
	// smallest change in leaf count at zero reduced cost. Residue is
	// true if the shortest path bound was computed. Recovered means
	// its unit edits were all realized in the hierarchy.
	Num, Den           uint64
	Modulus            int
	Residue, Recovered bool
	// BandChecks counts charged cells in the optional signed-capacity
	// step. Balanced indicates successful reconstruction from that step.
	BandChecks uint64
	Balanced   bool
}

// Exact reports equality of a certified lower bound and the attained
// trial count. A failure to certify does not imply suboptimality.
func (v MergeSplitDesign) Exact() bool { return v.Cover > 0 && v.Splits == v.Lower }

type budgetMove struct {
	delta   int
	penalty uint64
}
type budgetTurn struct{ add, remove budgetMove }
type budgetGraph struct {
	turns       []budgetTurn
	edges       []budgetMove
	pivot, drop budgetMove
}

const infinitePenalty = ^uint64(0)

// Reduced costs are nonnegative. A single expensive move may exceed
// one word; saturate instead of wrapping, and use only a finite path.
func movePenalty(a, b, c, d uint64) uint64 {
	h, l := bits.Mul64(a, b)
	x, y := bits.Mul64(c, d)
	lo, borrow := bits.Sub64(l, y, 0)
	hi, borrow := bits.Sub64(h, x, borrow)
	if borrow != 0 {
		panic("negative reduced cost")
	}
	if hi != 0 {
		return infinitePenalty
	}
	return lo
}

func (p *budgetBracket) graph() budgetGraph {
	t := &p.lo
	u, v := p.rate.n, p.rate.r
	g := budgetGraph{turns: make([]budgetTurn, len(t.items)), drop: budgetMove{-1, u}}
	for a := 1; a < t.side; a++ {
		for b := 1; b <= t.side-a; b++ {
			z, k := t.at(a-1, b-1), t.at(a, b).middle
			f := &g.turns[a*t.side+b]
			if k < t.degree-2 {
				r := movePenalty(v, z.extra+coverMarginal(k+1), u, uint64(z.leaves))
				f.add = budgetMove{z.leaves, r}
				g.edges = append(g.edges, f.add)
				if r == 0 && (g.pivot.delta == 0 || z.leaves < g.pivot.delta) {
					g.pivot = f.add
				}
			}
			if k > 0 {
				r := movePenalty(u, uint64(z.leaves), v, z.extra+coverMarginal(k))
				f.remove = budgetMove{-z.leaves, r}
				g.edges = append(g.edges, f.remove)
			}
		}
	}
	g.edges = append(g.edges, g.drop)
	if g.pivot.delta == 0 {
		panic("no free transition")
	}
	return g
}

// Relax how many nodes can take each move. Increasing a local arity
// more than once only makes its marginal price higher. Dropping a
// leaf after normalization has penalty Num. All vertices are residues
// modulo a zero-penalty increase, so no assumption about the absolute
// size of an intermediate forest is needed for the lower bound.
func (g *budgetGraph) shortest(target int, checks uint64) (uint64, []budgetMove) {
	m := g.pivot.delta
	if target == 0 {
		return 0, nil
	}
	if uint64(m)*uint64(m+len(g.edges)) > checks {
		return infinitePenalty, nil
	}
	price := make([]uint64, m)
	seen := make([]bool, m)
	via := make([]budgetMove, m)
	for i := 1; i < m; i++ {
		price[i] = infinitePenalty
	}
	for {
		here, best := -1, infinitePenalty
		for i, x := range price {
			if !seen[i] && x < best {
				here, best = i, x
			}
		}
		if here < 0 {
			return infinitePenalty, nil
		}
		if here == target {
			return best, via
		}
		seen[here] = true
		for _, v := range g.edges {
			to := (here + m + v.delta%m) % m
			if v.penalty < infinitePenalty-best && best+v.penalty < price[to] {
				price[to] = best + v.penalty
				via[to] = v
			}
		}
	}
}

func (p *budgetBracket) residueLower(r uint64) uint64 {
	delta := uint64(p.lo.d - p.lo.total.leaves)
	hi, lo := bits.Mul64(p.rate.n, delta)
	lo, carry := bits.Add64(lo, r, 0)
	hi += carry
	// A finite optimum costs no more than dropping at most modulus-1
	// leaves. In particular the quotient fits even when the numerator
	// does not. The zero-penalty change is a multiple of Den.
	q, z := bits.Div64(hi, lo, p.rate.r)
	if z != 0 {
		panic("residue price does not give integer cost")
	}
	return p.lo.total.extra + q
}

type budgetRequest struct {
	move  budgetMove
	count int
}
type budgetRequests []budgetRequest

func (a budgetRequests) use(v budgetMove, n int) int {
	for i := range a {
		if a[i].move == v {
			used := min(a[i].count, n)
			a[i].count -= used
			return used
		}
	}
	return 0
}

// The number of distinct edges is O(w^2). Linear lookups along
// a path of length <G fit the charged G*(G+edgeCount) time bound.
func (g *budgetGraph) edits(n int, via []budgetMove) (budgetRequests, int) {
	m := g.pivot.delta
	left := int64(n)
	var take budgetRequests
	record := func(v budgetMove, num int) {
		for i := range take {
			if take[i].move == v {
				take[i].count += num
				return
			}
		}
		take = append(take, budgetRequest{v, num})
	}
	for pos := n % m; pos != 0; {
		v := via[pos]
		record(v, 1)
		left -= int64(v.delta)
		pos = (pos + m - v.delta%m) % m
	}
	if left < 0 || left > 2*int64(linearMax) {
		return nil, 0
	}
	record(g.pivot, int(left/int64(m)))
	dropped := take.use(g.drop, m)
	return take, dropped
}

type budgetCopies struct {
	count, inc, dec, step int
}

// Number of occurrences is determined top down. Use at most one
// edit per parent. A different distribution might also work; a
// failed reconstruction leaves the price bound valid.
func (g *budgetGraph) allocate(t *budgetTable, take budgetRequests, drops int) []budgetCopies {
	z := make([]budgetCopies, len(t.items))
	limit := t.d + drops
	leaves := 0
	for diag := t.side; diag >= 2; diag-- {
		for a := 1; a < diag; a++ {
			b := diag - a
			pos := a*t.side + b
			x, v := &z[pos], g.turns[pos]
			if diag == t.side {
				x.count = 1
			}
			if x.count > limit {
				return nil
			}
			x.inc = take.use(v.add, x.count)
			x.dec = take.use(v.remove, x.count-x.inc)
			middle := int64(t.items[pos].middle)*int64(x.count) + int64(x.inc-x.dec)
			if middle < 0 || middle > int64(limit) {
				return nil
			}
			for j, child := range [3]int{pos - t.side, pos - 1, pos - t.side - 1} {
				amount := x.count
				if j == 2 {
					amount = int(middle)
				}
				if child < t.side || child%t.side == 0 {
					leaves += amount
					if leaves > limit {
						return nil
					}
				} else {
					z[child].count += amount
					if z[child].count > limit {
						return nil
					}
				}
			}
		}
	}
	if leaves != limit {
		return nil
	}
	for _, req := range take {
		if req.count != 0 {
			return nil
		}
	}
	return z
}

// Keep the first d leaves of the new forest. Deleting a suffix can
// only decrease the excess and cannot increase its reverse ratio.
func (t *budgetTable) realize(z []budgetCopies) MergeHierarchy {
	left := t.d
	h := make(MergeHierarchy, 0, 2*left-1)
	var emit func(int, int)
	emit = func(a, b int) {
		if a == 0 || b == 0 {
			h = append(h, 0)
			left--
			return
		}
		x := &z[a*t.side+b]
		k := t.at(a, b).middle + x.step
		if x.inc > 0 {
			k++
			x.inc--
		} else if x.dec > 0 {
			k--
			x.dec--
		}
		count := 0
		for j := 0; j < k+2 && left > 0; j++ {
			emit(budgetChild(a, b, k, j))
			count++
		}
		if count > 1 {
			h = append(h, count)
		}
	}
	for a := 1; a < t.side && left > 0; a++ {
		emit(a, t.side-a)
		if a > 1 {
			h = append(h, 2)
		}
	}
	if left != 0 {
		panic("insufficient leaves")
	}
	return h
}

// OptimizeMergeSplits tries to minimize split count for a prescribed
// reverse guarantee. It applies the same local table limits as
// DesignMergeBudget. An impossible shape returns ErrMergeLimit.
// Checks (default 2^24) covers the residue search G*(G+edges)
// plus optional signed-capacity DP tables. The latter also respect
// the physical array limit. On exhaustion a valid hierarchy and a
// lower bound are returned. Call Exact to check certification.
//
// Expected time is O(active + log^4(active+2) + checks) and space
// O(active + log^2(active+2) + checks). See docs/MERGE_RESIDUE.md
// and docs/MERGE_BANDS.md.
func OptimizeMergeSplits(active, maxDegree, cover int, checks uint64) (MergeSplitDesign, error) {
	var z MergeSplitDesign
	d := active
	if d < 0 || d > linearMax || maxDegree < 2 || cover < 1 {
		return z, ErrShape
	}
	if checks == 0 {
		checks = 1 << 24
	}
	b := budgetDegree(d, maxDegree)
	if degreeCoverRatio(d, b) > cover {
		return z, ErrMergeLimit
	}
	base := uint64(max(0, d-1))
	var h MergeHierarchy
	if degreeCoverRatio(d, 2) <= cover {
		tree, err := DesignMergeDegreeCover(d, 2)
		if err != nil {
			return z, err
		}
		h = tree.Hierarchy
		z.Lower, z.PriceLower = base, base
	} else {
		p := bracketBudget(cover, d, b)
		z.PriceLower, z.Lower = base+p.floor, base+p.floor
		z.Num, z.Den = p.rate.n, p.rate.r
		g := p.graph()
		z.Modulus = g.pivot.delta
		n := d - p.lo.total.leaves
		dist, via := g.shortest(n%z.Modulus, checks)
		if dist != infinitePenalty {
			if n%z.Modulus != 0 {
				checks -= uint64(z.Modulus) * uint64(z.Modulus+len(g.edges))
			}
			z.Residue = true
			z.Lower = base + p.residueLower(dist)
			if take, drops := g.edits(n, via); take != nil {
				if assigned := g.allocate(&p.lo, take, drops); assigned != nil {
					h = p.lo.realize(assigned)
					z.Recovered = true
				}
			}
		}
		if h == nil {
			if small, ok := budgetSmall(d, b, cover); ok {
				h = small
				bill, _ := hierarchyBill(h)
				if bill+base < z.Lower {
					panic("small tree below lower bound")
				}
				z.Lower = base + bill
			} else if h = p.refineWithComplement(&z, checks); h == nil {
				h = p.makeHierarchy(^uint64(0))
			}
		}
	}
	z.Hierarchy = h
	ratio, err := MergeHierarchyTransposeRatio(d, h)
	bill, peak := hierarchyBill(h)
	z.Splits, z.Cover, z.Degree = bill+base, ratio, peak
	if err != nil || z.Lower < z.PriceLower || z.Splits < z.Lower || z.Degree > b ||
		z.Cover > cover || (z.Recovered || z.Balanced) && z.Lower != z.Splits {
		panic("invalid split design")
	}
	return z, nil
}
