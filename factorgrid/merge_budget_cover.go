package factorgrid

import "math/bits"

// MergeBudgetDesign certifies a sharp reverse ratio (Cover) for its
// hierarchy, and a lower bound (Lower) for the best possible ratio in
// the same degree and split budget. Lower <= optimum <= Cover <= Lower+1.
// Splits is the actual trial count. Degree is the largest degree used,
// or zero with fewer than two leaves. MinimumSplits lower bounds the
// splits needed for ratio Lower. It can be smaller than the true minimum.
type MergeBudgetDesign struct {
	Hierarchy             MergeHierarchy
	Cover, Lower, Degree  int
	Splits, MinimumSplits uint64
}

// The smallest extra cost of a t-th middle child. Every hierarchy
// already pays d-1 for its d leaves, regardless of arities.
func coverMarginal(t int) uint64 {
	x := uint64(t)
	return x * (x + 3) / 2
}

func coverExcess(b int) uint64 {
	x := uint64(b)
	return (x - 1) * (x - 2) * (x + 3) / 6
}

// At price (price+fine/d)/d per leaf, maximize
//
//	price per leaf * leaves - excess.
//
// a is a suffix limit, b a prefix limit. Locations with a+b<=w+1
// are sufficient. When leaves>=d, store only d. Such a state will
// never be required as a complete subtree. Under a binary expansion
// its capacity propagates all the way up the diagonal.
type budgetPoint struct {
	leaves, middle int
	extra          uint64
}

type budgetTable struct {
	side, d, degree int
	price, fine     uint64
	items           []budgetPoint
	total           budgetPoint
}

func newBudgetTable(w, d, degree int) budgetTable {
	return budgetTable{side: w + 1, d: d, degree: degree, items: make([]budgetPoint, (w+1)*(w+1))}
}
func (t *budgetTable) at(a, b int) budgetPoint { return t.items[a*t.side+b] }

// Return the number of optional middle children worth paying for.
// Both products fit in 128 bits even at the physical input limit.
func (t *budgetTable) choose(p budgetPoint) int {
	x, y := bits.Mul64(t.price, uint64(p.leaves))
	lo, hi := 0, t.degree-1
	for lo+1 < hi {
		k := (lo + hi) / 2
		r, s := bits.Mul64(uint64(t.d), p.extra+coverMarginal(k))
		ok := x > r || x == r && y >= s
		if !ok && t.fine > 0 {
			// Compare the remaining difference times d with fine*leaves.
			// It is safe to multiply only after the short-circuit tests.
			l, borrow := bits.Sub64(s, y, 0)
			h, _ := bits.Sub64(r, x, borrow)
			ok = h == 0 && l <= uint64(p.leaves) && l*uint64(t.d) <= t.fine*uint64(p.leaves)
		}
		if ok {
			lo = k
		} else {
			hi = k
		}
	}
	return lo
}

func (t *budgetTable) fill(price, fine uint64) {
	t.price, t.fine = price, fine
	d := t.d
	t.total = budgetPoint{}
	for i := 0; i < t.side; i++ {
		t.items[i] = budgetPoint{leaves: 1}
		t.items[i*t.side] = budgetPoint{leaves: 1}
	}
	for a := 1; a < t.side; a++ {
		for b := 1; b <= t.side-a; b++ {
			x, y, z := t.at(a-1, b), t.at(a, b-1), t.at(a-1, b-1)
			p := budgetPoint{leaves: d}
			if x.leaves+y.leaves < d {
				k := t.choose(z)
				n := uint64(x.leaves+y.leaves) + uint64(k)*uint64(z.leaves)
				if n < uint64(d) {
					p = budgetPoint{int(n), k, x.extra + y.extra + uint64(k)*z.extra + coverExcess(k+2)}
				} else {
					p.middle = k
				}
			}
			t.items[a*t.side+b] = p
		}
		p := t.at(a, t.side-a)
		if t.total.leaves+p.leaves >= d {
			t.total = budgetPoint{leaves: d}
		} else {
			t.total.leaves += p.leaves
			t.total.extra += p.extra
		}
	}
}

// The grid 1/d² separates consecutive breakpoints whose denominators
// are less than d. Store the exact price of the crossing as rate.
type budgetBracket struct {
	lo, hi budgetTable
	floor  uint64
	rate   levelFraction
}

func bracketBudget(w, d, b int) budgetBracket {
	low, high := uint64(0), uint64(d)*coverMarginal(b-2)
	p := budgetBracket{lo: newBudgetTable(w, d, b), hi: newBudgetTable(w, d, b)}
	// Called only if d does not fit at price 0 but fits at high.
	for low+1 < high {
		mid := (low + high) / 2
		p.lo.fill(mid, 0)
		if p.lo.total.leaves < d {
			low = mid
		} else {
			high = mid
		}
	}
	l, r := uint64(0), uint64(d)
	for l+1 < r {
		v := (l + r) / 2
		p.lo.fill(low, v)
		if p.lo.total.leaves < d {
			l = v
		} else {
			r = v
		}
	}
	p.lo.fill(low, l)
	p.hi.fill(low, r)
	if p.lo.total.leaves >= d || p.hi.total.leaves < d {
		panic("missing hierarchy bracket")
	}
	k := uint64(d - p.lo.total.leaves)
	p.rate = p.lo.nextPrice()
	a, c := bits.Mul64(p.rate.n, k)
	u, rem := bits.Div64(a, c, p.rate.r)
	if rem != 0 {
		u++
	}
	p.floor = p.lo.total.extra + u
	return p
}

func budgetDegree(d, b int) int {
	// Same local table constraint as CompileMergeHierarchy.
	lo, hi := 2, min(d, b)+1
	for lo+1 < hi {
		m := (lo + hi) / 2
		if uint64(m)*uint64(m) <= uint64(linearMax) {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

// MergeCoverSplitBound returns a necessary lower bound on the total
// split count for reverse ratio at most cover. If that cover is
// impossible under maxDegree and the local table limit, ok is false.
// No hierarchy is built. A feasible lower bound alone is not a witness.
func MergeCoverSplitBound(active, maxDegree, cover int) (splits uint64, ok bool, err error) {
	d := active
	if d < 0 || d > linearMax || maxDegree < 2 || cover < 1 {
		return 0, false, ErrShape
	}
	if d < 2 {
		return 0, true, nil
	}
	b := budgetDegree(d, maxDegree)
	if cover < degreeCoverRatio(d, b) {
		return 0, false, nil
	}
	if cover >= degreeCoverRatio(d, 2) {
		return uint64(d - 1), true, nil
	}
	v := bracketBudget(cover, d, b)
	return uint64(d-1) + v.floor, true, nil
}

// DesignMergeBudget chooses a hierarchy for active ordered inputs,
// with both a maximum degree and a total split constraint. It covers
// arbitrary ordered hierarchies and all binary refinements inside
// each group. Maximum degrees are clipped to the compiler table
// limit. The result guarantees the optimal reverse ratio up to an
// additive one. Complexity for d active inputs is O(d+log^5(d+2))
// time and O(d+log^2(d+2)) words. See docs/MERGE_BUDGET_COVER.md.
func DesignMergeBudget(active, maxDegree int, splits uint64) (MergeBudgetDesign, error) {
	var empty MergeBudgetDesign
	d := active
	if d < 0 || d > linearMax || maxDegree < 2 {
		return empty, ErrShape
	}
	base := uint64(max(0, d-1))
	if splits < base {
		return empty, ErrMergeLimit
	}
	b := budgetDegree(d, maxDegree)
	w2 := degreeCoverRatio(d, 2)
	for w := degreeCoverRatio(d, b); w < w2; w++ {
		p := bracketBudget(w, d, b)
		if base+p.floor > splits {
			continue
		}
		var h MergeHierarchy
		lower, bound := w, base+p.floor
		if chosen, ok := budgetSmall(d, b, w); ok {
			price, _ := hierarchyBill(chosen)
			if price+base <= splits {
				h, bound = chosen, price+base
			} else {
				lower = w + 1
				bound, _, _ = MergeCoverSplitBound(d, b, lower)
			}
		}
		if h == nil {
			h = p.makeHierarchy(splits - base)
		}
		c, e := MergeHierarchyTransposeRatio(d, h)
		if e != nil || c < lower || c > w+1 {
			panic("invalid hierarchy cover")
		}
		cost, degree := hierarchyBill(h)
		if degree > b || cost+base > splits {
			panic("invalid hierarchy cost")
		}
		return MergeBudgetDesign{h, c, lower, degree, cost + base, bound}, nil
	}
	z, e := DesignMergeDegreeCover(d, 2)
	if e != nil {
		return empty, e
	}
	peak := 0
	if d > 1 {
		peak = 2
	}
	return MergeBudgetDesign{z.Hierarchy, z.Cover, w2, peak, base, base}, nil
}

func hierarchyBill(h MergeHierarchy) (uint64, int) {
	sum, degree := uint64(0), 0
	for _, b := range h {
		if b > 0 {
			sum += coverExcess(b)
			degree = max(degree, b)
		}
	}
	return sum, degree
}

// The low instance includes every equality at its own price. Until
// some vertex switches arity, all subtree scores are affine. The first
// additional child to break even determines the next breakpoint.
func (t *budgetTable) nextPrice() levelFraction {
	var rate levelFraction
	for a := 1; a < t.side; a++ {
		for b := 1; b <= t.side-a; b++ {
			k := t.at(a, b).middle
			if k == t.degree-2 {
				continue
			}
			z := t.at(a-1, b-1)
			v := levelFraction{z.extra + coverMarginal(k+1), uint64(z.leaves)}
			if rate.r == 0 || v.less(rate) {
				rate = v
			}
		}
	}
	if rate.r == 0 {
		panic("no marginal price")
	}
	x, y := rate.n, rate.r
	for y != 0 {
		x, y = y, x%y
	}
	return levelFraction{rate.n / x, rate.r / x}
}
