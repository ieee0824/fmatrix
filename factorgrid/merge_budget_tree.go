package factorgrid

// Child j, numbered from zero, among k+2 children.
func budgetChild(a, b, k, j int) (int, int) {
	if j <= k {
		a--
	}
	if j > 0 {
		b--
	}
	return a, b
}

// Project a complete, unsaturated cell to the consecutive leaves [l,r).
// Every induced unary vertex is suppressed. All coordinates are local.
func (t *budgetTable) part(dst MergeHierarchy, a, b, l, r int) MergeHierarchy {
	if r-l == 1 {
		return append(dst, 0)
	}
	k := t.at(a, b).middle
	children := 0
	for j := 0; j < k+2 && r > 0; j++ {
		x, y := budgetChild(a, b, k, j)
		n := t.at(x, y).leaves
		if l < n {
			dst = t.part(dst, x, y, max(l, 0), min(n, r))
			children++
		}
		l -= n
		r -= n
	}
	if children >= 2 {
		dst = append(dst, children)
	}
	return dst
}

// Each physical gap gets six times its share of the excess of its
// unique owner. w[i] is between leaves i and i+1, with a free sentinel
// between the last and the first leaf.
func (t *budgetTable) weights(w []int, a, b int) {
	if a == 0 || b == 0 {
		return
	}
	k := t.at(a, b).middle
	for j := 0; j < k+2; j++ {
		x, y := budgetChild(a, b, k, j)
		n := t.at(x, y).leaves
		t.weights(w[:n], x, y)
		if j <= k {
			w[n-1] = k * (k + 5)
		}
		w = w[n:]
	}
}

func cheapestBudgetArc(w []int, k int) int {
	var score uint64
	for _, v := range w[:k-1] {
		score += uint64(v)
	}
	best, lo := score, 0
	for i := 1; i < len(w); i++ {
		score += uint64(w[(i+k-2)%len(w)])
		score -= uint64(w[i-1])
		if score < best {
			best, lo = score, i
		}
	}
	return lo
}

type budgetFragment struct {
	a, b, need            int
	insert, parent, after int
}
type budgetBuilder struct {
	*budgetBracket
	h       MergeHierarchy
	partial budgetFragment
}

func (v *budgetBuilder) growth(a, b, need int) {
	x, y := v.lo.at(a, b), v.hi.at(a, b)
	if need == 0 {
		v.h = v.lo.part(v.h, a, b, 0, x.leaves)
		return
	}
	if y.leaves < v.hi.d && need == y.leaves-x.leaves {
		v.h = v.hi.part(v.h, a, b, 0, y.leaves)
		return
	}
	// Upgrade all old children first, in order. A truncated child has
	// enough capacity for any request reaching it.
	k := x.middle
	old := uint64(v.hi.at(a-1, b).leaves + v.hi.at(a, b-1).leaves)
	mid := v.hi.at(a-1, b-1)
	old += uint64(k) * uint64(mid.leaves)
	if old >= uint64(x.leaves+need) {
		for j := 0; j < k+2; j++ {
			u, t := budgetChild(a, b, k, j)
			delta := min(need, v.hi.at(u, t).leaves-v.lo.at(u, t).leaves)
			v.growth(u, t, delta)
			need -= delta
		}
		v.h = append(v.h, k+2)
		return
	}
	// More middle children are needed. Each complete child is
	// strictly smaller than the target, including the middle one.
	extra := x.leaves + need - int(old)
	k += extra / mid.leaves
	tail := extra % mid.leaves
	if k > y.middle || k == y.middle && tail > 0 {
		panic("missing middle child")
	}
	for j := 0; j < k+2; j++ {
		u, t := budgetChild(a, b, k, j)
		if tail > 0 && j == k+1 {
			v.partial = budgetFragment{a: a - 1, b: b - 1, need: tail, insert: len(v.h)}
		}
		v.h = v.hi.part(v.h, u, t, 0, v.hi.at(u, t).leaves)
	}
	if tail > 0 {
		v.partial.parent = len(v.h)
	}
	v.h = append(v.h, k+2)
}

func insertBudget(dst MergeHierarchy, at int, extra MergeHierarchy) MergeHierarchy {
	m, n := len(dst), len(extra)
	dst = append(dst, extra...)
	copy(dst[at+n:], dst[at:m])
	copy(dst[at:], extra)
	return dst
}

func (p *budgetBracket) makeHierarchy(room uint64) MergeHierarchy {
	d := p.lo.d
	v := budgetBuilder{budgetBracket: p, h: make(MergeHierarchy, 0, 2*d-1)}
	left := d - p.lo.total.leaves
	for a := 1; a < p.lo.side; a++ {
		b := p.lo.side - a
		delta := min(left, p.hi.at(a, b).leaves-p.lo.at(a, b).leaves)
		v.growth(a, b, delta)
		left -= delta
		if a > 1 {
			v.h = append(v.h, 2)
		}
		if v.partial.need > 0 && v.partial.after == 0 {
			v.partial.after = len(v.h)
		}
	}
	if left != 0 {
		panic("unfilled budget")
	}
	u := v.partial
	if u.need == 0 {
		return v.h
	}
	// First try to keep the partially filled middle child in place.
	// Only the parent's marginal cost and the child's excess are new.
	n := p.hi.at(u.a, u.b).leaves
	c, _ := hierarchyBill(v.h)
	marginal := coverMarginal(v.h[u.parent] - 1)
	try := func(part MergeHierarchy) bool {
		charge, _ := hierarchyBill(part)
		if c+marginal+charge > room {
			return false
		}
		v.h[u.parent]++
		v.h = insertBudget(v.h, u.insert, part)
		return true
	}
	if try(p.hi.part(nil, u.a, u.b, 0, u.need)) || try(p.hi.part(nil, u.a, u.b, n-u.need, n)) {
		return v.h
	}
	weights := make([]int, n)
	p.hi.weights(weights, u.a, u.b)
	start := cheapestBudgetArc(weights, u.need)
	last := start + u.need
	piece := p.hi.part(nil, u.a, u.b, start, min(last, n))
	if last <= n {
		if try(piece) {
			return v.h
		}
	} else {
		piece = p.hi.part(piece, u.a, u.b, 0, last-n)
		piece = append(piece, 2)
	}
	// At most one extra diagonal slot. A binary join has no excess.
	// Any two pieces fit in this slot even if the arc wraps around.
	return insertBudget(v.h, u.after, append(piece, 2))
}
