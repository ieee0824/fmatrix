package factorgrid

// MergeCoreStats describes the irreducible intervals left after
// contracting unused inputs and making every possible zero-excess cut.
// Splits is the number of split candidates sent to the exact optimizer.
type MergeCoreStats struct {
	Active, Count, Widest int
	Splits                uint64
}

func (p *MergeTree) CoreStats() (MergeCoreStats, bool) {
	if p == nil || p.core == nil {
		return MergeCoreStats{}, false
	}
	return *p.core, true
}

// A leaf unused by all outputs of support at least two never takes
// part in a join. Its coefficient products still have to be emitted.
func sparseCore(r int, entries []mergeEntry, rank []int) ([]mergeEntry, int) {
	weight := make([]int, r)
	for _, e := range entries {
		weight[e.out]++
	}
	count := 0
	for _, e := range entries {
		if weight[e.out] > 1 {
			rank[e.leaf] = 1
			count++
		}
	}
	k := 0
	for i, v := range rank {
		if v != 0 {
			rank[i] = k
			k++
		}
	}
	core := make([]mergeEntry, 0, count)
	for _, e := range entries {
		if weight[e.out] > 1 {
			e.leaf = rank[e.leaf]
			core = append(core, e)
		}
	}
	return core, k
}

// A boundary with zero excess stays free when another cut is made
// elsewhere. Hence all maximal executions of the following loop
// leave the same set of uncut boundaries.
func peelBoundaries(d int, g []pairGuard) ([]int, int) {
	q := newGuardQueue(d, g)
	priority := make([]int, d)
	for k := range priority {
		priority[k] = 1
	}
	seen := 0
	for seen < d-1 && q.nodes[1].min == 0 {
		k, _ := q.cut()
		priority[k] = -seen
		seen++
	}
	return priority, seen
}

// Restrict entries to each core only once. Compress local output IDs;
// clearing an r-element array separately in each component could take
// quadratic time even if every component contained only three leaves.
func peelDepth(d, r int, entries []mergeEntry, opt MergeOptions) ([]int, mergeMax, *MergeCoreStats, error) {
	rank := make([]int, d)
	core, n := sparseCore(r, entries, rank)
	stats := &MergeCoreStats{Active: n}
	if n < 2 {
		return rank, mergeMax{}, stats, nil
	}
	_, g := mergeGuards(n, r, core)
	peel := peelBoundaries
	if opt.Mode == MergeWaves {
		peel = waveBoundaries
	}
	priority, seen := peel(n, g)
	if seen == n-1 {
		return rank, newMergeMax(priority), stats, nil
	}
	limit := opt.Checks
	if limit == 0 {
		limit = 1 << 26
	}
	limit -= uint64(d + r + len(entries)) // checked before compileEntries
	order := linearOrder(len(core), func(i int) uint64 { return uint64(core[i].leaf) })
	mapping := make([]int, r)
	var local []mergeEntry
	var touched []int
	for l := 0; l < n; {
		h := l + 1
		for h < n && priority[h] == 1 {
			h++
		}
		if h == l+1 {
			l = h
			continue
		}
		w := uint64(h - l)
		if w*w > uint64(linearMax) {
			return nil, mergeMax{}, nil, ErrMergeLimit
		}
		steps := w * (w - 1) * (w + 1) / 6
		if steps > limit {
			return nil, mergeMax{}, nil, ErrMergeLimit
		}
		limit -= steps
		stats.Splits += steps
		stats.Widest = max(stats.Widest, h-l)
		stats.Count++
		local = local[:0]
		touched = touched[:0]
		for len(order) > 0 && core[order[0]].leaf < h {
			e := core[order[0]]
			order = order[1:]
			if e.leaf < l {
				continue
			}
			if mapping[e.out] == 0 {
				touched = append(touched, e.out)
				mapping[e.out] = len(touched)
			}
			e.leaf -= l
			e.out = mapping[e.out] - 1
			local = append(local, e)
		}
		for _, out := range touched {
			mapping[out] = 0
		}
		split, _ := mergeIntervals(h-l, len(touched), local)
		depths := splitDepth(h-l, MergeIntervals, split).values
		for i := 1; i < h-l; i++ {
			priority[l+i] = depths[i] - seen
		}
		l = h
	}
	return rank, newMergeMax(priority), stats, nil
}
