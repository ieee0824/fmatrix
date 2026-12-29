package rowsum

// Options controls structural preprocessing, never the mathematical
// result. Zero budgets allow sixteen incident edge pairs per nonzero in
// total. A negative budget skips this decomposition. It is safe to skip
// it: the four candidate sums still run on the full reduced graph.
type Options struct{ WedgeBudget int64 }

// Stats counts formal additions and multiplications per right column.
// The lower bound is for disjoint, cancellation-free additions of the
// prepared atoms. It does not constrain other matrix algorithms.
type Stats struct {
	ExactCores, Omissions                               int
	Rows, Cols, Nonzeros, ActiveRows, Atoms, Multiplies int
	DirectAdditions, Additions, LowerBound              int
	DuplicateRows, DuplicateAtoms, Private              int
	CoreRows, CoreAtoms, CoreEdges                      int
	Wedges                                              int64
	Parts, JoinAdds                                     int
}

// Optimal certifies a minimum addition count in the stated model.
// A false result leaves a gap and does not imply suboptimality.
func (s Stats) Optimal() bool { return s.LowerBound == s.Additions }

func reduced(a relation, c *circuit, s *Stats) (relation, []int, []id, []pending) {
	names := make([]id, a.cols)
	for i := range names {
		names[i] = id(i + 1)
	}
	g := incidence(a)
	undo := g.peel(c, names, s)
	var b relation
	var rows []int
	var inputs []id
	for j, v := range g.v[a.rows:] {
		if v.deg > 0 {
			inputs = append(inputs, names[j])
			g.v[a.rows+j].mark = uint32(len(inputs) - 1)
		}
	}
	for i, v := range g.v[:a.rows] {
		if v.deg == 0 {
			continue
		}
		for t := v.head; t != 0; t = g.arcs[t].next {
			b.edges = append(b.edges, edge{len(rows), int(g.v[g.arcs[t].to].mark)})
		}
		rows = append(rows, i)
	}
	b.rows, b.cols = len(rows), len(inputs)
	return b, rows, inputs, undo
}

func solve(a relation, budget *int64, s *Stats) circuit {
	c := start(a.rows, a.cols)
	b, rows, atoms, undo := reduced(a, &c, s)
	if len(b.edges) > 0 {
		if p, ok := missing(b); ok {
			s.Omissions++
			c.join(p, rows, atoms)
			restore(&c, undo)
			return c
		}
		var parts components
		// All degrees two on one side are already optimal by transposition.
		if len(b.edges) > 2*max(b.rows, b.cols) {
			parts = rectangles(b, budget, s)
		}
		if parts.count > 1 {
			split(b, parts, rows, atoms, &c, s)
		} else {
			c.join(finish(b, s), rows, atoms)
		}
	}
	restore(&c, undo)
	return c
}

// Relabel each component locally, solve it and retain just its sums.
// Re-run the twin and leaf rules after a split. We do one round of
// rectangle decomposition to bound the size of the planner's workspace.
func split(b relation, p components, rows []int, atoms []id, c *circuit, s *Stats) {
	s.Parts += p.count
	head := make([]int, len(p.parent))
	next := make([]int, len(p.parent))
	for j := len(next) - 1; j >= 0; j-- {
		r := p.root(j)
		next[j] = head[r]
		head[r] = j + 1
	}
	type label struct{ stamp, local int }
	rr, aa := make([]label, b.rows), make([]label, b.cols)
	used := 0
	for part, h := range head {
		if h == 0 {
			continue
		}
		if next[h-1] == 0 {
			e := b.edges[h-1]
			r := rows[e.row]
			if c.out[r] != 0 {
				c.lower++
			}
			c.out[r] = c.add(c.out[r], atoms[e.col])
			used++
			continue
		}
		var d relation
		var subrows []int
		var subatoms []id
		for j := h; j != 0; j = next[j-1] {
			e := b.edges[j-1]
			r, x := &rr[e.row], &aa[e.col]
			if r.stamp != part+1 {
				*r = label{part + 1, len(subrows)}
				subrows = append(subrows, rows[e.row])
			}
			if x.stamp != part+1 {
				*x = label{part + 1, len(subatoms)}
				subatoms = append(subatoms, atoms[e.col])
			}
			d.edges = append(d.edges, edge{r.local, x.local})
		}
		d.rows, d.cols = len(subrows), len(subatoms)
		var zero int64
		c.join(solve(d, &zero, s), subrows, subatoms)
		used += d.rows
	}
	s.JoinAdds += used - b.rows
}
