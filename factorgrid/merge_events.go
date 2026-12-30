package factorgrid

// A merge occurrence is indexed by its original entry number. Its neighbors
// refer to the same output, in the chosen direction. slot is the beginning
// of its coefficient's bucket within this leaf, pos its final lexical rank.
type mergeOccurrence struct {
	prev, next int
	slot, pos  int
}

// mergeEvents emits the nonempty boxes for one direction. Coordinates are
// in that direction, including when reverse is true. The next leaf b is d
// if absent. For an interval [l,r] split after t, count a box exactly when
// l <= c, a <= t, and r < b. All three indices are zero-based.
//
// With linear static range maxima and fixed-width coefficient sorting,
// time and space are O(d+r+len(entries)). No dense leaf/output table is used.
func mergeEvents(d, r int, entries []mergeEntry, reverse bool, emit func(a, c, b int)) {
	mergeHistory(d, r, entries, reverse, emit, nil)
}

// pair(i,j,h) visits each consecutive pair of nonzero positions. For a
// history ending at j, h is one plus the last position where that history
// differs from its predecessor in reversed-prefix order. Use j+1 if first.
func mergeHistory(d, r int, entries []mergeEntry, reverse bool, emit func(a, c, b int), pair func(i, j, h int)) {
	mergeScan(d, r, entries, reverse, emit, pair, nil)
}

// visit gets original entry IDs and predecessor IDs in lexical order.
// last means the history includes every nonzero of this output.
func mergeScan(d, r int, entries []mergeEntry, reverse bool, emit func(a, c, b int), pair func(i, j, h int), visit func(id, prev, h int, last bool)) {
	mergeMarkedScan(d, r, entries, reverse, emit, pair, visit, nil)
}

// Each representative also needs its original entry ID when the
// price of a split depends on numerical prefix sums for that row.
func mergeMarkedScan(d, r int, entries []mergeEntry, reverse bool, emit func(a, c, b int), pair func(i, j, h int), visit func(id, prev, h int, last bool), marked func(id, c int)) {
	n := len(entries)
	if n == 0 {
		return
	}
	leaf := func(i int) int {
		a := entries[i].leaf
		if reverse {
			return d - 1 - a
		}
		return a
	}

	// Stable scatter by leaf after sorting on the full coefficient. The
	// particular order of nonzero coefficients doesn't matter, only equality.
	end := make([]int, d)
	for i := range entries {
		end[leaf(i)]++
	}
	width, total := 0, 0
	for a, count := range end {
		if count > width {
			width = count
		}
		end[a] = total
		total += count
	}
	ids := linearOrder(n, func(i int) uint64 { return uint64(entries[i].value) })
	byLeaf := make([]int, n)
	for _, i := range ids {
		a := leaf(i)
		byLeaf[end[a]] = i
		end[a]++
	}

	// Initially queue only the first occurrence of each output. Later
	// occurrences arrive from their predecessors, in predecessor leaf order.
	incoming := ids
	fill := make([]int, d)
	last := make([]int, r) // entry number plus one, zero means absent
	occ := make([]mergeOccurrence, n)
	lo := 0
	for a, hi := range end {
		fill[a] = lo
		slot := 0
		for j, i := range byLeaf[lo:hi] {
			if j == 0 || entries[i].value != entries[byLeaf[lo+j-1]].value {
				slot = j
			}
			out := entries[i].out
			prev := last[out] - 1
			occ[i] = mergeOccurrence{prev: prev, next: -1, slot: slot}
			if prev < 0 {
				incoming[fill[a]] = i
				fill[a]++
			} else {
				occ[prev].next = i
			}
			last[out] = i + 1
		}
		lo = hi
	}

	nextLeaf := func(i int) int {
		if j := occ[i].next; j >= 0 {
			return leaf(j)
		}
		return d
	}
	higher := func(i, j int) bool {
		bi, bj := nextLeaf(i), nextLeaf(j)
		return bi > bj || bi == bj && entries[i].out < entries[j].out
	}

	// rangeMax[a](u,v) is one plus the last differing leaf for ranks
	// u < v at a, or zero if identical. In lexical order this is the
	// maximum adjacent difference on [u,v). Empty intervals never occur.
	rangeMax := make([]func(int, int) int, d)
	diffs := make([]int, n)
	bucket := last[:width] // outputs are distinct within each leaf
	cuts := make([]int, width)
	stack := make([]int, 0, width)
	lo = 0
	for a, hi := range end {
		if lo == hi {
			continue
		}
		order := byLeaf[lo:hi]
		for j := range order {
			bucket[j] = j
			cuts[j] = a + 1 // no higher-priority occurrence yet
		}
		// Stable grouping by the current coefficient prepends it to the
		// earlier lexical order. Earlier predecessor leaves have more
		// leading zeros, so their records already arrive first.
		for _, i := range incoming[lo:hi] {
			k := occ[i].slot
			pos := bucket[k]
			bucket[k]++
			occ[i].pos = pos
			order[pos] = i
		}

		if len(order) > 1 {
			h := diffs[lo : hi-1 : hi-1]
			for j := range h {
				x, y := occ[order[j]], occ[order[j+1]]
				u, v := x.prev, y.prev
				switch {
				case x.slot != y.slot:
					h[j] = a + 1
				case v < 0:
					// Both chains end here, as absent predecessors
					// come first within a coefficient bucket.
					h[j] = 0
				case u < 0 || leaf(u) != leaf(v):
					h[j] = leaf(v) + 1
				default:
					h[j] = rangeMax[leaf(u)](occ[u].pos, occ[v].pos)
				}
			}
			rmq := newMergeMax(h)
			rangeMax[a] = rmq.get

			// Only the nearest higher-priority occurrence on either
			// side can minimize the last differing leaf: moving farther
			// away only enlarges the interval used for the maximum.
			for pass := 0; (emit != nil || marked != nil) && pass < 2; pass++ {
				stack = stack[:0]
				for k := range order {
					j := k
					if pass != 0 {
						j = len(order) - 1 - k
					}
					for len(stack) > 0 && higher(order[j], order[stack[len(stack)-1]]) {
						stack = stack[:len(stack)-1]
					}
					if len(stack) > 0 {
						u, v := stack[len(stack)-1], j
						if u > v {
							u, v = v, u
						}
						if c := rmq.get(u, v); c < cuts[j] {
							cuts[j] = c
						}
					}
					stack = append(stack, j)
				}
			}
		}

		for j, i := range order {
			b := nextLeaf(i)
			if pair != nil || visit != nil {
				h := a + 1
				if j > 0 {
					h = diffs[lo+j-1]
				}
				if pair != nil && occ[i].prev >= 0 {
					pair(leaf(occ[i].prev), a, h)
				}
				if visit != nil {
					visit(i, occ[i].prev, h, b == d)
				}
			}
			if marked != nil {
				marked(i, cuts[j]-1)
			}
			if emit != nil && cuts[j] != 0 {
				emit(a, cuts[j]-1, b)
			}
			// Even an occurrence that emitted nothing is part of the
			// lexical order needed by its successor.
			if b < d {
				incoming[fill[b]] = occ[i].next
				fill[b]++
			}
		}
		lo = hi
	}
}
