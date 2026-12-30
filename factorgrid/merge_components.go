package factorgrid

// MergeComponentStats describes searches in the construction direction.
// Active counts positions used by any nonsingleton output. Leaves counts
// those positions once per component. Widest is the largest component,
// Width the largest actual group degree. Pairs counts distinct consecutive
// nonzero pairs, including both positions and coefficients. Trivial counts
// components with only one distinct output. These require no split search.
// Factor compares Additions to the sum of the independent component optima.
type MergeComponentStats struct {
	Active, Leaves, Count, Widest int
	Pairs, Trivial, Width, Factor int
	Additions                     int
	Splits                        uint64
}

// CompileMergeComponents connects outputs that share a consecutive pair
// of nonzero terms, and chooses one ordered tree per connected component.
// Width zero minimizes additions exactly within this model. Width >= 2
// imposes CompileMergeTiers' hierarchy on the active positions of each
// component. Leaf products are shared across the entire program.
//
// Checks charges m+n+len(terms) and (q^3-q)/6 per searched group of
// degree q. Time is linear in this charge, space O(m+n+len(terms)+b^2)
// for b the largest searched degree. ByRows optimizes the transpose.
// The returned program always implements the original matrix.
func CompileMergeComponents(terms []MergeTerm, m, n, width int, opt MergeSearchOptions) (*MergeTree, MergeComponentStats, error) {
	if width < 0 || width == 1 {
		return nil, MergeComponentStats{}, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, MergeComponentStats{}, err
	}
	if s.k == 0 {
		p, err := s.build(mergeMax{})
		if err != nil {
			return nil, MergeComponentStats{}, err
		}
		return p, MergeComponentStats{Factor: 1}, nil
	}

	// Build the leaves once, before replacing physical positions by
	// component-local ones. Each nonzero wire now identifies one atom.
	b := linearBuilder{inputs: s.d, limit: s.opt.Gates}
	values := make([]wire, len(s.entries), 2*len(s.entries))
	b.scaleLeaves(s.entries, values)
	if b.full {
		return nil, MergeComponentStats{}, ErrMergeLimit
	}
	part, size, pairs := s.pairComponents(values)
	priority, z, err := s.componentOrder(width, part, size, values)
	if err != nil {
		return nil, MergeComponentStats{}, err
	}
	z.Pairs = pairs

	// No output crosses two component ranges. All queries are inside
	// one of the trees, so the priorities between trees are irrelevant.
	rank := make([]int, len(priority))
	for i := range rank {
		rank[i] = i
	}
	joins, heads, roots := sparseForks(s.r, s.entries, s.order, rank, newMergeMax(priority))
	values = values[:len(s.entries)+len(joins)]
	b.resolveForks(joins, heads, values)
	if b.full {
		return nil, MergeComponentStats{}, ErrMergeLimit
	}
	out := make([]wire, s.r)
	for i, ref := range roots {
		if ref >= 0 {
			out[i] = values[ref]
		}
	}
	program, ok := b.finish(out)
	if !ok {
		return nil, MergeComponentStats{}, ErrMergeLimit
	}
	return &MergeTree{program: program, reverse: opt.ByRows}, z, nil
}

// Link consecutive occurrences of each pair instead of making a clique.
// Component zero is reserved for empty and singleton outputs.
func (s *mergeSearch) pairComponents(values []wire) (part, size []int, pairs int) {
	part = make([]int, s.r)
	var gaps []int
	for i := 1; i < len(s.order); i++ {
		row := s.entries[s.order[i]].out
		if s.entries[s.order[i-1]].out == row {
			gaps = append(gaps, i)
			part[row] = -1
		}
	}
	key := func(i int) uint64 {
		j := gaps[i]
		return uint64(values[s.order[j-1]])<<32 | uint64(values[s.order[j]])
	}
	adj := make([][]int, s.r)
	last := -1
	for _, i := range linearOrder(len(gaps), key) {
		if last < 0 || key(last) != key(i) {
			pairs++
		} else {
			u := s.entries[s.order[gaps[last]]].out
			v := s.entries[s.order[gaps[i]]].out
			adj[u] = append(adj[u], v)
			adj[v] = append(adj[v], u)
		}
		last = i
	}
	size = []int{0}
	var queue []int
	for i, c := range part {
		if c >= 0 {
			continue
		}
		part[i] = len(size)
		queue = append(queue[:0], i)
		for j := 0; j < len(queue); j++ {
			for _, v := range adj[queue[j]] {
				if part[v] < 0 {
					part[v] = part[i]
					queue = append(queue, v)
				}
			}
		}
		size = append(size, len(queue))
	}
	return part, size, pairs
}

// Each entry keeps its original index and output. After scaleLeaves the
// position field is needed only to schedule forks. Replace it in place
// with the position in the concatenation of all component trees.
func (s *mergeSearch) componentOrder(width int, part, size []int, values []wire) ([]int, MergeComponentStats, error) {
	z := MergeComponentStats{Active: s.k, Count: len(size) - 1, Factor: 1}
	ids := linearOrder(len(s.entries), func(i int) uint64 {
		e := s.entries[i]
		return uint64(part[e.out])<<32 | uint64(e.leaf)
	})
	var priority []int
	for len(ids) > 0 {
		c := part[s.entries[ids[0]].out]
		if c == 0 {
			// sparseForks reads the first rank even for a singleton.
			s.entries[ids[0]].leaf = 0
			ids = ids[1:]
			continue
		}
		core := s.core[:0]
		k, last, equal := 0, -1, true
		var atom wire
		for len(ids) > 0 && part[s.entries[ids[0]].out] == c {
			i := ids[0]
			ids = ids[1:]
			e := s.entries[i]
			if e.leaf != last {
				k++
				last, atom = e.leaf, values[i]
			} else if values[i] != atom {
				equal = false
			}
			e.leaf = k - 1
			core = append(core, e)
			s.entries[i].leaf = len(priority) + e.leaf
		}
		b := k
		if width > 0 {
			b = min(b, width)
		}
		z.Leaves += k
		z.Widest = max(z.Widest, k)
		z.Width = max(z.Width, b)

		// Distinct coordinates were checked on input. A full rectangle
		// with one atom per column has only one distinct output. Avoid
		// the cubic search even for a very wide single row.
		if equal && len(core)%k == 0 && len(core)/k == size[c] {
			z.Trivial++
			z.Additions += k - 1
			priority = appendComponentCuts(priority, k, b)
			continue
		}

		t, err := planTiers(k, b, s.room)
		if err != nil {
			return nil, MergeComponentStats{}, err
		}
		s.room -= t.splits
		local := mergeSearch{k: k, core: core}
		cuts, stats := local.tierOrder(t)
		priority = append(priority, cuts...)
		z.Factor = max(z.Factor, stats.Factor)
		z.Splits += stats.Splits
		for _, cost := range stats.ByLevel {
			z.Additions += cost
		}
	}
	return priority, z, nil
}

// Prefix order within each group. A higher tier must receive higher
// priorities than all boundaries strictly inside its children.
func appendComponentCuts(priority []int, k, width int) []int {
	offset := len(priority)
	priority = append(priority, make([]int, k)...)
	next := 2 - k
	for span := 1; ; span *= width {
		count := 1 + (k-1)/span
		for j := 1; j < count; j++ {
			if j%width != 0 {
				priority[offset+j*span] = next
				next++
			}
		}
		if count <= width {
			return priority
		}
	}
}
