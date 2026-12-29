package rowsum

// Options controls structural preprocessing. WedgeBudget defaults to
// 16 times the number of nonzero entries. A negative value skips the
// square-component pass. Positive values opt into additional searches:
// OverlapBudget counts unordered wedges in the cheaper orientation,
// FactorBudget counts work for safe rectangle substitutions, and
// ConflictBudget limits a small independent-set solver. ExtraBudget counts tested
// splits for a search over missing intermediate sums. Limits are
// shared between residuals. They never change the numerical answer.
type Options struct {
	WedgeBudget    int64
	OverlapBudget  int64
	FactorBudget   int64
	ConflictBudget int64
	ExtraBudget    int64
}

type planner struct {
	left  Options
	stats *Stats
}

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
	OverlapWedges, FactorWork, ConflictWork, ExtraWork  int64
	OverlapCores, LaminarCores, PairCores               int
	Factored, FactorComplete, ConflictCores, ExtraCores int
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

func (builder *planner) solve(a relation, allowSplit bool) circuit {
	s := builder.stats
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
		if allowSplit && len(b.edges) > 2*max(b.rows, b.cols) {
			parts = rectangles(b, &builder.left.WedgeBudget, s)
		}
		if parts.count > 1 {
			builder.split(b, parts, rows, atoms, &c)
		} else {
			c.join(builder.improve(b, finish(b, s)), rows, atoms)
		}
	}
	restore(&c, undo)
	return c
}

// Relabel each component locally, solve it and retain just its sums.
// Re-run the twin and leaf rules after a split. We do one round of
// rectangle decomposition to bound the size of the planner's workspace.
func (builder *planner) split(b relation, p components, rows []int, atoms []id, c *circuit) {
	s := builder.stats
	s.Parts += p.count
	s.JoinAdds += joinParts(b, p, rows, atoms, c, func(d relation) circuit { return builder.solve(d, false) }) - b.rows
}

// Split by incidence, relabel endpoints in each part and return the
// number of nonempty partial outputs, including singleton parts.
func joinParts(b relation, p components, rows []int, atoms []id, c *circuit, solvePart func(relation) circuit) int {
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
		c.join(solvePart(d), subrows, subatoms)
		used += d.rows
	}
	return used
}
