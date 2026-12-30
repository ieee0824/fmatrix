package factorgrid

// MergeTerm specifies one nonzero entry using zero-based matrix indices.
type MergeTerm struct {
	Row, Col int
	Value    int64
}

// splitDepth holds minus the depth of the unique branching node
// separating two consecutive leaves. The maximum between arbitrary
// ordered leaves is minus the depth of their lowest common ancestor.
// Its position is immaterial: disjoint nodes at equal depth cannot
// give rise to the same nonzero left or right expression.
func splitDepth(d int, mode MergeMode, split []int) mergeMax {
	v := make([]int, d)
	if mode == MergePrefix {
		for i := 1; i < d; i++ {
			v[i] = i + 1 - d
		}
	} else {
		var visit func(int, int, int)
		visit = func(lo, hi, h int) {
			if hi <= lo+1 {
				return
			}
			t := lo + (hi-lo)/2
			if split != nil {
				t = split[lo*d+hi-1]
			}
			v[t] = -h
			visit(lo, t, h+1)
			visit(t, hi, h+1)
		}
		visit(0, d, 0)
	}
	return newMergeMax(v)
}

// Give singleton outputs their leaf wire directly. For optimization
// only, omit their entries and contract the leaves now used by no
// nontrivial output. Gaps in an ordered tree can always be reinserted.
func sparseDepth(d, r int, entries []mergeEntry, opt MergeOptions) ([]int, mergeMax, error) {
	rank := make([]int, d)
	if opt.Mode != MergeIntervals {
		for i := range rank {
			rank[i] = i
		}
		return rank, splitDepth(d, opt.Mode, nil), nil
	}
	core, k := sparseCore(r, entries, rank)
	if k == 0 {
		return rank, mergeMax{}, nil
	}
	limit, err := mergeBudget(k, opt)
	if err != nil || len(core) > limit {
		return nil, mergeMax{}, ErrMergeLimit
	}

	split, _ := mergeIntervals(k, r, core)
	return rank, splitDepth(k, opt.Mode, split), nil
}

type mergeDemand struct{ left, right, next int }

// A row with u nonzeros needs only the u-1 forks where a nonzero
// from each child is used. Schedule those forks in descending depth.
// Record references below len(entries) are the original leaves.
// A missing output gets the explicit reference -1.
func sparseForks(r int, entries []mergeEntry, order, rank []int, depth mergeMax) ([]mergeDemand, []int, []int) {
	heads := make([]int, len(rank))
	roots := make([]int, r)
	for i := range roots {
		roots[i] = -1
	}
	var joins []mergeDemand
	var values, stack []int
	pop := func() {
		k := len(stack) - 1
		h := stack[k]
		stack = stack[:k]
		joins = append(joins, mergeDemand{values[k], values[k+1], heads[h]})
		heads[h] = len(joins)
		values = values[:k+1]
		values[k] = len(entries) + len(joins) - 1
	}
	for len(order) != 0 {
		first := entries[order[0]]
		values = append(values[:0], order[0])
		prev := rank[first.leaf]
		order = order[1:]
		for len(order) > 0 && entries[order[0]].out == first.out {
			j := order[0]
			order = order[1:]
			cur := rank[entries[j].leaf]
			h := -depth.get(prev+1, cur+1)
			for len(stack) != 0 && stack[len(stack)-1] > h {
				pop()
			}
			stack = append(stack, h)
			values = append(values, j)
			prev = cur
		}
		for len(stack) > 0 {
			pop()
		}
		// A local optimizer can ask for only the fork schedule with r=0.
		if r != 0 {
			roots[first.out] = values[0]
		}
	}
	return joins, heads, roots
}

// IDs are actual wires. Group each level by left ID, touching only
// the buckets used on this level. One stamp per bucket suffices.
func (b *linearBuilder) resolveForks(joins []mergeDemand, heads []int, values []wire) {
	if len(joins) == 0 {
		return
	}
	size := 1 + b.inputs + min(b.limit, len(b.ops)+len(joins))
	lists, stamp := make([]int, size), make([]int, size)
	known := make([]wire, size)
	base := len(values) - len(joins)
	var used []wire
	for h := len(heads) - 1; h >= 0; h-- {
		used = used[:0]
		for j := heads[h]; j > 0; {
			item := &joins[j-1]
			x := values[item.left]
			if lists[x] == 0 {
				used = append(used, x)
			}
			next := item.next
			item.next = lists[x]
			lists[x] = j
			j = next
		}
		for _, x := range used {
			tag := lists[x]
			lists[x] = 0
			for j := tag; j > 0; j = joins[j-1].next {
				y := values[joins[j-1].right]
				if stamp[y] != tag {
					stamp[y] = tag
					known[y] = b.add(x, y)
					if b.full {
						return
					}
				}
				values[base+j-1] = known[y]
			}
		}
	}
}

func (b *linearBuilder) scaleLeaves(entries []mergeEntry, values []wire) {
	last := make([]int64, b.inputs)
	current := make([]wire, b.inputs)
	for _, j := range linearOrder(len(entries), func(i int) uint64 { return uint64(entries[i].value) }) {
		e := entries[j]
		if last[e.leaf] != e.value {
			last[e.leaf] = e.value
			current[e.leaf] = b.scale(wire(1+e.leaf), e.value)
			if b.full {
				return
			}
		}
		values[j] = current[e.leaf]
	}
}

// CompileMergeSparse takes arbitrary-order distinct nonzero terms
// without materializing a dense matrix. Zero values and duplicate
// coordinates are rejected. Fixed trees take O(m+n+s) time and space,
// s=len(terms). Interval search adds O(k³) time and O(k²) space.
// MergeGuarded takes O(m+n+(s+k)log(k+1)) time and O(m+n+s)
// space for k input positions in the chosen orientation.
// MergeCores adds the sum of the cubes of the remaining component
// widths to time and the square of their maximum width to space.
// MergeWaves removes the logarithmic factor from the prepass.
// In MergeIntervals, Checks counts only the submatrix induced
// by outputs with two or more nonzeros and their k incident leaves.
func CompileMergeSparse(terms []MergeTerm, m, n int, opt MergeOptions) (*MergeTree, error) {
	if min(m, n) < 1 || max(m, n) > linearMax || len(terms) > linearMax ||
		opt.Gates < 0 || opt.Gates > linearMax || opt.Mode == MergeGreedy || opt.Mode > MergeWaves {
		return nil, ErrShape
	}
	if opt.Gates == 0 {
		opt.Gates = 1 << 20
	}
	d, r := n, m
	if opt.ByRows {
		d, r = r, d
	}
	if opt.Mode >= MergeGuarded {
		if limit, err := guardLimit(m, n, opt); err != nil || len(terms) > limit {
			return nil, ErrMergeLimit
		}
	}
	entries, err := mergeTerms(terms, m, n, opt.ByRows)
	if err != nil {
		return nil, err
	}
	return compileEntries(entries, d, r, opt)
}

func mergeTerms(terms []MergeTerm, m, n int, byRows bool) ([]mergeEntry, error) {
	entries := make([]mergeEntry, len(terms))
	for i, v := range terms {
		if v.Row < 0 || v.Row >= m || v.Col < 0 || v.Col >= n || v.Value == 0 {
			return nil, ErrShape
		}
		e := mergeEntry{v.Col, v.Row, v.Value}
		if byRows {
			e.out, e.leaf = e.leaf, e.out
		}
		entries[i] = e
	}

	return entries, nil
}

func mergeEntryOrder(entries []mergeEntry) ([]int, error) {
	key := func(i int) uint64 { e := entries[i]; return uint64(e.out)<<32 | uint64(e.leaf) }
	order := linearOrder(len(entries), key)
	for i := 1; i < len(order); i++ {
		if key(order[i]) == key(order[i-1]) {
			return nil, ErrShape
		}
	}

	return order, nil
}

func compileEntries(entries []mergeEntry, d, r int, opt MergeOptions) (*MergeTree, error) {
	order, err := mergeEntryOrder(entries)
	if err != nil {
		return nil, err
	}
	res := &MergeTree{reverse: opt.ByRows}
	var rank []int
	var depth mergeMax
	if opt.Mode == MergeCores || opt.Mode == MergeWaves {
		var err error
		rank, depth, res.core, err = peelDepth(d, r, entries, opt)
		if err != nil {
			return nil, err
		}
	} else if opt.Mode == MergeGuarded {
		base, g := mergeGuards(d, r, entries)
		priority, extra := guardOrder(d, g)
		res.guarded = true
		res.pairs = int32(base)
		res.lower = base + extra
		rank = make([]int, d)
		for i := range rank {
			rank[i] = i
		}
		depth = newMergeMax(priority)
	} else {
		var err error
		rank, depth, err = sparseDepth(d, r, entries, opt)
		if err != nil {
			return nil, err
		}
	}
	return emitMerges(res, d, r, opt.Gates, entries, order, rank, depth)
}

// Emit the full sparse program, including outputs and coefficient
// products dropped by a search that only needs to count additions.
func emitMerges(res *MergeTree, d, r, gates int, entries []mergeEntry, order, rank []int, depth mergeMax) (*MergeTree, error) {
	forks, heads, roots := sparseForks(r, entries, order, rank, depth)
	values := make([]wire, len(entries)+len(forks))
	b := linearBuilder{inputs: d, limit: gates}
	b.scaleLeaves(entries, values)
	if b.full {
		return nil, ErrMergeLimit
	}
	b.resolveForks(forks, heads, values)
	if b.full {
		return nil, ErrMergeLimit
	}
	out := make([]wire, r)
	for i, v := range roots {
		if v >= 0 {
			out[i] = values[v]
		}
	}
	p, ok := b.finish(out)
	if !ok {
		return nil, ErrMergeLimit
	}
	res.program = p
	return res, nil
}
