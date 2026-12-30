package factorgrid

// MergeHierarchyStats describes a supplied ordered hierarchy. Cover
// is the sharp worst addition ratio in the reverse direction. Cost is
// the actual number of additions in the construction direction. Rows
// and Symbols count local branching records and their nonzero terms.
type MergeHierarchyStats struct {
	Active, Groups, Width, Cover int
	Rows, Symbols, Cost          int
	Splits                       uint64
}

// CompileMergeHierarchy minimizes the additions among all binary
// refinements of hierarchy. A 0 stands for one active input, in
// increasing order. A degree replaces that many pending consecutive
// subtrees. A preparatory pass excludes outputs of arity <2 and uses
// only positions present in the remaining outputs. All original
// coordinates are restored for execution. With ByRows, the pass acts
// on the transpose and Cover applies to the direction of Mul.
//
// Checks charges m+n+len(terms) plus the sum of (b^3-b)/6 for all
// internal degrees b. At maximum degree B, time is linear in this
// charge and auxiliary space is O(m+n+len(terms)+B^2). The result
// owns its data. No assumption on the depth of the hierarchy is made.
func CompileMergeHierarchy(terms []MergeTerm, m, n int, h MergeHierarchy, opt MergeSearchOptions) (*MergeTree, MergeHierarchyStats, error) {
	s, e := prepareMergeSearch(terms, m, n, opt)
	if e != nil {
		return nil, MergeHierarchyStats{}, e
	}
	return s.compileHierarchy(h)
}

func (s *mergeSearch) compileHierarchy(h MergeHierarchy) (*MergeTree, MergeHierarchyStats, error) {
	priority, z, e := s.hierarchyOrder(h)
	if e != nil {
		return nil, MergeHierarchyStats{}, e
	}
	p, e := s.build(newMergeMax(priority))
	if e != nil {
		return nil, MergeHierarchyStats{}, e
	}
	return p, z, nil
}

type hierarchyGroup struct{ offset, degree int }
type hierarchyCuts struct {
	nodes    []hierarchyGroup
	boundary []int
}

// A group of b children owns b-1 consecutive ranks above all of
// its descendants. Fill the ranks first in increasing, then in
// decreasing order across the physical boundaries of the group.
func decodeHierarchy(d int, h MergeHierarchy, room uint64) (hierarchyCuts, MergeHierarchyStats, error) {
	var z MergeHierarchyStats
	c, e := MergeHierarchyTransposeRatio(d, h)
	if e != nil {
		return hierarchyCuts{}, z, e
	}
	z.Active, z.Cover, z.Groups = d, c, len(h)-d
	v := hierarchyCuts{nodes: make([]hierarchyGroup, 0, z.Groups), boundary: make([]int, 0, max(0, d-1))}
	var stack []int
	leaf := 0
	for _, b := range h {
		if b == 0 {
			stack = append(stack, leaf)
			leaf++
			continue
		}
		if uint64(b)*uint64(b) > uint64(linearMax) {
			return hierarchyCuts{}, MergeHierarchyStats{}, ErrMergeLimit
		}
		price := levelCost(b, b)
		if price > room {
			return hierarchyCuts{}, MergeHierarchyStats{}, ErrMergeLimit
		}
		room -= price
		z.Splits += price
		z.Width = max(z.Width, b)
		v.nodes = append(v.nodes, hierarchyGroup{len(v.boundary), b})
		first := len(stack) - b
		v.boundary = append(v.boundary, stack[first+1:]...)
		stack = stack[:first+1]
	}
	return v, z, nil
}

// Query the rightmost boundary of the highest group crossed by
// each gap, then the leftmost one. A rank shared by all boundaries
// would only identify the group, losing the two local coordinates.
func (v hierarchyCuts) assign(t *tierTape, core []mergeEntry, d int) ([]int, mergeMax) {
	owner := make([]int, len(v.boundary))
	ranks := make([]int, d)
	for g, u := range v.nodes {
		for j := range u.degree - 1 {
			k := u.offset + j
			owner[k] = g
			ranks[v.boundary[k]] = k
		}
	}
	rmq := newMergeMax(ranks)
	end := make([]int, len(core))
	for i := len(core) - 2; i >= 0; i-- {
		x, y := core[t.order[i]], core[t.order[i+1]]
		if x.out == y.out {
			hi := rmq.get(x.leaf+1, y.leaf+1)
			g := owner[hi]
			end[i] = 1 + hi - v.nodes[g].offset
			t.next[i] = t.heads[g]
			t.heads[g] = i + 1
		}
	}
	// The old RMQ will not be queried again. Reuse its input buffer.
	for _, u := range v.nodes {
		for j := range u.degree - 1 {
			ranks[v.boundary[u.offset+j]] = u.offset + u.degree - 2 - j
		}
	}
	return end, newMergeMax(ranks)
}

func (a *tierLocal) gatherHierarchy(t *tierTape, core []mergeEntry, g int, u hierarchyGroup, end []int, start mergeMax) {
	a.rows, a.terms = a.rows[:0], a.terms[:0]
	add := func(pos, i int) {
		a.terms = append(a.terms, mergeEntry{pos, len(a.rows), int64(t.label[i])})
	}
	for k := t.heads[g] - 1; k >= 0; {
		x, y := core[t.order[k]], core[t.order[k+1]]
		left := u.offset + u.degree - 2 - start.get(x.leaf+1, y.leaf+1)
		edge := tierEnds{left: t.mate[k]}
		add(left, k)
		for k >= 0 && core[t.order[k]].out == x.out {
			add(end[k], k+1)
			edge.right = t.mate[k+1]
			k = t.next[k] - 1
		}
		a.rows = append(a.rows, edge)
	}
}

func (s *mergeSearch) hierarchyOrder(h MergeHierarchy) ([]int, MergeHierarchyStats, error) {
	d := s.k
	v, z, e := decodeHierarchy(d, h, s.room)
	if e != nil || d == 0 {
		return nil, z, e
	}
	t := initialTierTape(d, z.Groups, s.core)
	end, start := v.assign(&t, s.core, d)
	var a tierLocal
	priority := make([]int, d)
	next := 2 - d
	for g, u := range v.nodes {
		a.gatherHierarchy(&t, s.core, g, u, end, start)
		split, cost := a.solve(&t, u.degree)
		z.Cost += cost
		z.Rows += len(a.rows)
		z.Symbols += len(a.terms)
		// The stack depth depends on local degree only.
		var emit func(int, int)
		emit = func(lo, hi int) {
			if hi-lo < 2 {
				return
			}
			k := (lo + hi) / 2
			if split != nil {
				k = split[lo*u.degree+hi-1]
			}
			emit(lo, k)
			emit(k, hi)
			priority[v.boundary[u.offset+k-1]] = next
			next++
		}
		emit(0, u.degree)
	}
	if next != 1 {
		panic("incomplete ordered hierarchy")
	}
	return priority, z, nil
}
