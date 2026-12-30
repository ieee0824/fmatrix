package factorgrid

// Each entry maximizes the number of leaves at its exact cost by
// minimizing the nonnegative loss. Local costs are absolute; global
// costs are signed changes from the supporting anchor.
type fixedChoice struct {
	cost int64
	loss uint64
	tree *fixedRecipe
	edit *fixedEdit
}

// The base is either a leaf or a pair of binary children. Each extension
// links one selected middle child. A nil recipe means an unused slot.
type fixedRecipe struct {
	left, right  *fixedRecipe
	prev, middle *fixedRecipe
}

type fixedEdit struct {
	prev  *fixedEdit
	batch *fixedBatch
	tree  *fixedRecipe
}

type fixedGroup struct {
	menu    []fixedChoice
	copies  int
	lo, hi  fixedChoice
	batches []*fixedBatch
}

type fixedBatch struct {
	count    int
	current  fixedChoice
	override []*fixedRecipe
}

func (g *fixedGroup) extremes() {
	found := false
	for _, v := range g.menu {
		if v.loss != 0 {
			continue
		}
		if !found || v.cost < g.lo.cost {
			g.lo = v
		}
		if !found || v.cost > g.hi.cost {
			g.hi = v
		}
		found = true
	}
	if !found {
		panic("no price-optimal menu entry")
	}
}

func (g *fixedGroup) reserve(v fixedChoice, n int) {
	if n > 0 {
		g.batches = append(g.batches, &fixedBatch{count: n, current: v})
		g.copies -= n
	}
}

func (g *fixedGroup) take() *fixedRecipe {
	for _, b := range g.batches {
		if b.count > 0 {
			b.count--
			if k := len(b.override); k != 0 {
				v := b.override[k-1]
				b.override = b.override[:k-1]
				return v
			}
			return b.current.tree
		}
	}
	panic("missing fixed-degree copy")
}

func (s *fixedBudget) charge(work uint64) bool {
	if work > s.checks {
		return false
	}
	s.checks -= work
	return true
}

func (s *fixedBudget) local(i int) []fixedChoice {
	v := &s.state[i]
	if v.menu != nil {
		return v.menu
	}
	n := s.side
	if i < n || i%n == 0 {
		if s.records == 0 {
			return nil
		}
		s.records--
		v.menu = []fixedChoice{{tree: &fixedRecipe{}}}
		return v.menu
	}
	left := s.local(i - n)
	if left == nil {
		return nil
	}
	right := s.local(i - 1)
	if right == nil {
		return nil
	}
	table := s.join(left, right, false, nil, s.bound, 0)
	for k := 1; k <= s.degree-2 && table != nil; k++ {
		child := s.slot(i-n-1, coverMarginal(k))
		if child == nil {
			return nil
		}
		table = s.join(table, child, true, nil, s.bound, 0)
	}
	v.menu = table
	return table
}

// The contribution to the optimum is max(score - fee*den, 0).
// Closing loses that contribution; opening loses the opposite positive
// part, plus the internal loss of the chosen child.
func (s *fixedBudget) slot(i int, fee uint64) []fixedChoice {
	score, charge := s.state[i].score, s.den*fee
	closed, open := max(score, charge)-charge, max(score, charge)-score
	var result []fixedChoice
	if closed < s.bound {
		if s.records == 0 {
			return nil
		}
		s.records--
		result = append(result, fixedChoice{loss: closed})
	}
	if open < s.bound {
		child := s.local(i)
		if child == nil || !s.charge(uint64(len(child))) {
			return nil
		}
		for _, v := range child {
			if v.loss+open < s.bound {
				if s.records == 0 {
					return nil
				}
				s.records--
				v.cost += int64(fee)
				v.loss += open
				result = append(result, v)
			}
		}
	}
	return result
}

// A single sparse convolution for binary children, added middle
// children and changes of the global menu choices. Keep only the
// winning backpointer per cost. The map is never iterated over.
func (s *fixedBudget) join(x, y []fixedChoice, middle bool, batch *fixedBatch, limit uint64, span int64) []fixedChoice {
	if !s.charge(uint64(len(x)) * uint64(len(y))) {
		return nil
	}
	indices := make(map[int64]int)
	type link struct{ a, b int }
	var via []link
	var out []fixedChoice
	for a, p := range x {
		for b, q := range y {
			loss := p.loss + q.loss
			if loss >= limit {
				continue
			}
			cost := p.cost + q.cost
			if batch != nil {
				cost -= batch.current.cost
				if cost < -span || cost > span {
					continue
				}
			}
			idx, ok := indices[cost]
			if ok {
				if out[idx].loss <= loss {
					continue
				}
				out[idx].loss = loss
				via[idx] = link{a, b}
				continue
			}
			if s.records == 0 {
				return nil
			}
			s.records--
			indices[cost] = len(out)
			out = append(out, fixedChoice{cost: cost, loss: loss})
			via = append(via, link{a, b})
		}
	}
	for k, at := range via {
		u, v := x[at.a], y[at.b]
		switch {
		case batch != nil:
			out[k].edit = u.edit
			if v.cost != batch.current.cost {
				out[k].edit = &fixedEdit{u.edit, batch, v.tree}
			}
		case middle:
			out[k].tree = u.tree
			if v.tree != nil {
				out[k].tree = &fixedRecipe{prev: u.tree, middle: v.tree}
			}
		default:
			out[k].tree = &fixedRecipe{left: u.tree, right: v.tree}
		}
	}
	return out
}

// Suppose floor is the rounded supporting cost and slack its rounding
// residue in scaled units. A plan of cost floor+k reaches the target
// iff its total loss is at most slack+k*den.
func (s *fixedBudget) repair(floor int64, slack uint64, anchor int64) (int64, bool) {
	if anchor == floor {
		return anchor, true
	}
	best := anchor
	// A strict improvement has k <= best-floor-1. Independently,
	// some optimum has loss strictly below bound.
	cutoff := func() uint64 {
		k := uint64(best - floor - 1)
		if k >= s.bound/s.den {
			return s.bound
		}
		return k*s.den + slack + 1
	}
	limit := cutoff()
	width := anchor - floor
	for _, g := range s.groups {
		for _, opt := range g.menu {
			if opt.loss < limit {
				width = max(width, opt.cost)
			}
		}
	}
	if width > 1<<30 {
		return 0, false
	}
	span := 2 * width * width
	var changes *fixedEdit
	table := []fixedChoice{{}}
search:
	for _, g := range s.groups {
		var menu []fixedChoice
		for _, v := range g.menu {
			if v.loss < limit {
				menu = append(menu, v)
			}
		}
		if len(menu) < 2 {
			continue
		}
		for _, batch := range g.batches {
			for k := int64(0); k < min(int64(batch.count), 2*width); k++ {
				table = s.join(table, menu, false, batch, limit, span)
				if table == nil {
					return 0, false
				}
				// Complete any partial solution by keeping every
				// remaining copy at its zero-loss baseline.
				for _, entry := range table {
					cost := anchor + entry.cost
					if cost < floor || cost >= best {
						continue
					}
					gap := uint64(cost - floor)
					if gap < s.bound/s.den && entry.loss > slack+gap*s.den {
						continue
					}
					best, changes = cost, entry.edit
					if best == floor {
						break search
					}
					limit = cutoff()
				}
			}
		}
	}
	for p := changes; p != nil; p = p.prev {
		b := p.batch
		b.override = append(b.override, p.tree)
	}
	return best, true
}
