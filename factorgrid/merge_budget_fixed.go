package factorgrid

import "errors"

// ErrMergeFixedLimit means the optional exact fixed-degree search hit a
// work or storage limit. It does not certify infeasibility. See
// OptimizeMergeSplits for an alternative returning certified bounds.
var ErrMergeFixedLimit = errors.New("factorgrid: exact fixed-degree cover search limit")

const (
	fixedDefaultChecks = 1 << 24
	fixedRecordLimit   = 1 << 19
)

// OptimizeFixedMergeSplits minimizes the split count for active ordered
// leaves, maximum degree maxDegree and reverse ratio at most cover.
// It uses the same compiler degree clipping as OptimizeMergeSplits.
// On success the returned hierarchy is optimal and Exact reports true.
// ErrMergeLimit means the requested cover is impossible. ErrMergeFixedLimit
// means the exact search was refused, with no partial result.
//
// Checks (default 2^24) charges active, then for the general case
// degree*(cover+1)^2, unforced slot occurrences in the fixed skeleton,
// child entries scanned to form menus and pairs tested by the DPs.
// Additional caps are 2^19 cumulative menu/DP records and a 2^30
// limit on the cost range used in the repair.
// See docs/MERGE_FIXED_COVER.md for the proof, caps and cost model.
func OptimizeFixedMergeSplits(active, maxDegree, cover int, checks uint64) (MergeSplitDesign, error) {
	var z MergeSplitDesign
	d := active
	if d < 0 || d > linearMax || maxDegree < 2 || cover < 1 {
		return z, ErrShape
	}
	b := budgetDegree(d, maxDegree)
	if cover < degreeCoverRatio(d, b) {
		return z, ErrMergeLimit
	}
	if checks == 0 {
		checks = fixedDefaultChecks
	}
	if checks < uint64(d) {
		return z, ErrMergeFixedLimit
	}
	checks -= uint64(d)
	base := uint64(max(0, d-1))
	z.PriceLower = base
	var expected uint64
	if cover >= degreeCoverRatio(d, 2) {
		tree, err := DesignMergeDegreeCover(d, 2)
		if err != nil {
			return MergeSplitDesign{}, err
		}
		z.Hierarchy = tree.Hierarchy
	} else {
		p := bracketBudget(cover, d, b)
		z.PriceLower += p.floor
		z.Num, z.Den = p.rate.n, p.rate.r
		if small, ok := budgetSmall(d, b, cover); ok {
			z.Hierarchy = small
			expected, _ = hierarchyBill(small)
		} else {
			h, extra, ok := fixedBudgetSearch(&p, checks)
			if !ok {
				return MergeSplitDesign{}, ErrMergeFixedLimit
			}
			z.Hierarchy, expected = h, extra
		}
	}
	ratio, err := MergeHierarchyTransposeRatio(d, z.Hierarchy)
	bill, peak := hierarchyBill(z.Hierarchy)
	if err != nil || ratio > cover || peak > b || bill != expected || base+bill < z.PriceLower {
		panic("invalid fixed-degree certificate")
	}
	z.Cover, z.Degree = ratio, peak
	z.Splits, z.Lower = base+bill, base+bill
	return z, nil
}

// The rate n/r supports the *leaf target*. All scores and losses here
// are in units of 1/r. No multiplication of a total price by r is needed.
type fixedBudget struct {
	side, degree int
	den, bound   uint64 // bound = r * largest marginal cost
	checks       uint64
	records      int
	state        []fixedState
	groups       []*fixedGroup
}

type fixedState struct {
	score   uint64 // saturated at twice bound
	count   int    // forced copies from the diagonal, before any menus
	forced  int    // mandatory first middle children per occurrence
	options []*fixedGroup
	menu    []fixedChoice
}

func fixedBudgetSearch(p *budgetBracket, checks uint64) (MergeHierarchy, uint64, bool) {
	side, b := p.lo.side, p.lo.degree
	initial := uint64(b) * uint64(side*side)
	if initial > checks {
		return nil, 0, false
	}
	s := fixedBudget{
		side: side, degree: b, den: p.rate.r,
		bound:  coverMarginal(b-2) * p.rate.r,
		checks: checks - initial, records: fixedRecordLimit,
		state: make([]fixedState, side*side),
	}
	s.fill(p.rate.n)
	low, ok := s.partition()
	if !ok {
		return nil, 0, false
	}
	if low != int64(p.lo.total.extra) {
		panic("incorrect minimum supporting cost")
	}

	// At expense floor the total allowed loss is exactly slack.
	// Both factors of the remainder product are < 2^28.
	need := uint64(p.lo.d - p.lo.total.leaves)
	rem := (p.rate.n % s.den) * need % s.den
	slack := (s.den - rem) % s.den
	floor := int64(p.floor)
	bulk := s.anchor(floor - low)
	bill, ok := s.repair(floor, slack, floor+bulk)
	if !ok {
		return nil, 0, false
	}
	return s.emit(p.lo.d), uint64(bill), true
}

// The cap is exact enough: any child with score >= 2*bound
// is mandatory at all its possible prices. A lower score is exact.
func (s *fixedBudget) fill(num uint64) {
	n, limit := s.side, 2*s.bound
	for a := 0; a < n; a++ {
		s.state[a].score = num
		s.state[a*n].score = num
	}
	for a := 1; a < n; a++ {
		for b := 1; a+b <= n; b++ {
			i := a*n + b
			x := s.state[i-n].score + s.state[i-1].score
			z := s.state[i-n-1].score
			for j := 1; j <= s.degree-2 && x < limit; j++ {
				price := s.den * coverMarginal(j)
				if price >= z {
					break
				}
				x += z - price
			}
			s.state[i].score = min(x, limit)
		}
		s.state[a*n+n-a].count = 1
	}
}

// Descend only through binary children and forced middle children.
// Each other slot is one independent menu with a copy count. A slot
// and everything below it must stay together until its menu is built.
func (s *fixedBudget) partition() (int64, bool) {
	var low int64
	n := s.side
	for diag := n; diag >= 2; diag-- {
		for a := 1; a < diag; a++ {
			i := a*n + diag - a
			x := &s.state[i]
			m := x.count
			if m == 0 {
				continue
			}
			s.state[i-n].count += m
			s.state[i-1].count += m
			child := i - n - 1
			for j := 1; j <= s.degree-2; j++ {
				fee := coverMarginal(j)
				if s.state[child].score >= s.bound+s.den*fee {
					x.forced++
					s.state[child].count += m
					low += int64(m) * int64(fee)
					continue
				}
				v := s.slot(child, fee)
				if v == nil {
					return 0, false
				}
				g := &fixedGroup{menu: v, copies: m}
				g.extremes()
				low += int64(m) * g.lo.cost
				x.options = append(x.options, g)
				s.groups = append(s.groups, g)
			}
			if !s.charge(uint64(m) * uint64(len(x.options))) {
				return 0, false
			}
		}
	}
	return low, true
}

// Begin at the cheapest zero-loss plan. Buy full same-price upgrades
// without crossing the target. If still short, one unused upgrade is
// enough: after the scan each available full step exceeds the remainder.
// An intermediate tied choice can reduce the last overshoot.
func (s *fixedBudget) anchor(need int64) int64 {
	for _, g := range s.groups {
		step := g.hi.cost - g.lo.cost
		if step > 0 {
			n := min(int64(g.copies), need/step)
			g.reserve(g.hi, int(n))
			need -= n * step
		}
	}
	if need > 0 {
		var owner *fixedGroup
		var take fixedChoice
		var size int64
		for _, g := range s.groups {
			if g.copies == 0 {
				continue
			}
			for _, v := range g.menu {
				step := v.cost - g.lo.cost
				if v.loss == 0 && step >= need && (owner == nil || step < size) {
					owner, take, size = g, v, step
				}
			}
		}
		if owner == nil {
			panic("missing supporting upgrade")
		}
		owner.reserve(take, 1)
		need -= size
	}
	for _, g := range s.groups {
		g.reserve(g.lo, g.copies)
	}
	return -need
}

// Expand only the first d leaves. The unforced groups at any parent
// all produce the same middle state, so their order is immaterial.
// A suppressed unary node simply contributes its only child.
func (s *fixedBudget) emit(d int) MergeHierarchy {
	h := make(MergeHierarchy, 0, 2*d-1)
	left := d
	leaf := func() {
		h = append(h, 0)
		left--
	}
	var local func(*fixedRecipe)
	local = func(t *fixedRecipe) {
		base := t
		for base.prev != nil {
			base = base.prev
		}
		if base.left == nil || left == 1 {
			leaf()
			return
		}
		local(base.left)
		arity := 1
		for p := t; left > 0 && p.prev != nil; p = p.prev {
			local(p.middle)
			arity++
		}
		if left > 0 {
			local(base.right)
			arity++
		}
		if arity > 1 {
			h = append(h, arity)
		}
	}
	n := s.side
	var visit func(int)
	visit = func(i int) {
		if i < n || i%n == 0 || left == 1 {
			leaf()
			return
		}
		v := &s.state[i]
		visit(i - n)
		arity := 1
		for j := 0; j < v.forced && left > 0; j++ {
			visit(i - n - 1)
			arity++
		}
		for _, g := range v.options {
			if left == 0 {
				break
			}
			if t := g.take(); t != nil {
				local(t)
				arity++
			}
		}
		if left > 0 {
			visit(i - 1)
			arity++
		}
		if arity > 1 {
			h = append(h, arity)
		}
	}
	for a := 1; a < n && left > 0; a++ {
		visit(a*n + n - a)
		if a > 1 {
			h = append(h, 2)
		}
	}
	if left != 0 {
		panic("insufficient fixed-degree leaves")
	}
	return h
}
