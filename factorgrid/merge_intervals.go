package factorgrid

// Sweep right endpoints. Every active history ending at leaf a
// contributes to an interval [l,h] and a split t (l<t<=h) when
// l<=c and t<=a<=h. Opposite histories subtract the parts confined
// entirely to the right child. Both are suffix sums in (c,a).
type mergeChange struct{ next, remove, restore int }

type mergeSweep struct {
	d           int
	delta, head []int
	changes     []mergeChange
}

func newMergeSweep(d, n int, entries []mergeEntry) mergeSweep {
	return taggedSweep(d, n, entries, nil)
}

// mergeTagged gives every nonempty output a global symbol for its
// complete restriction. Equal symbols mean equal sparse words. A full
// word can be interleaved with partial histories of other outputs, so
// advance the symbol on every lexical change, even for a partial word.
func mergeTagged(d int, entries []mergeEntry, id []int, next int) ([]int, int, int) {
	clear(id)
	z := taggedSweep(d, len(id), entries, func(i, prev, h int, last bool) {
		if h > 0 {
			next++
		}
		if last {
			id[entries[i].out] = next
		}
	})
	split, cost := solveMergeDP(d, len(entries), z.delta, z.advance)
	return split, cost, next
}

func taggedSweep(d, n int, entries []mergeEntry, visit func(id, prev, h int, last bool)) mergeSweep {
	z := mergeSweep{d: d, delta: make([]int, d*d), head: make([]int, d)}
	change := func(at, remove, restore int) {
		z.changes = append(z.changes, mergeChange{z.head[at], remove, restore})
		z.head[at] = len(z.changes)
	}
	// All entries with a>h are invisible. Count them from the start
	// and withdraw them only when their next nonzero enters the interval.
	mergeScan(d, n, entries, false, func(a, c, b int) {
		if c < 0 {
			return
		}
		z.delta[c*d+a]++
		if b < d {
			change(b, c*d+a, -1)
		}
	}, nil, visit)
	mergeEvents(d, n, entries, true, func(a, c, b int) {
		if c < 0 {
			return
		}
		a, c, b = d-1-a, d-1-c, d-1-b
		// The row starts on the right exactly when b<l<=a.
		at := -1
		if b >= 0 {
			at = b*d + a
		}
		change(c, a*d+a, at)
	})
	return z
}
func (z mergeSweep) advance(h int) {
	for v := z.head[h]; v != 0; {
		e := z.changes[v-1]
		z.delta[e.remove]--
		if e.restore >= 0 {
			z.delta[e.restore]++
		}
		v = e.next
	}
}

// With these checks d^3 and all gate prices fit even for d near the
// limit. The cap accounts for one cell per interval of length one
// and exactly one unit for each nontrivial split of each interval.
func mergeBudget(d int, opt MergeOptions) (int, error) {
	k := uint64(d)
	if k*k > uint64(linearMax) {
		return 0, ErrMergeLimit
	}
	cap := opt.Checks
	if cap == 0 {
		cap = 1 << 26
	}
	steps := k + k*(k-1)*(k+1)/6
	if steps > cap {
		return 0, ErrMergeLimit
	}
	return int(min(uint64(linearMax), cap-steps)), nil
}

// At most s additions can occur in any partial tree (one fewer
// addition than nonzero terms per active row before sharing).
func mergeIntervals(d, n int, entries []mergeEntry) (split []int, price int) {
	z := newMergeSweep(d, n, entries)
	return solveMergeDP(d, len(entries), z.delta, z.advance)
}
func solveMergeDP(d, count int, delta []int, advance func(int)) (split []int, price int) {
	split = make([]int, d*d)
	dp := make([]int, d*d)
	sums := make([]int, d)
	for h := range d {
		advance(h)
		clear(sums[:h+1])
		for l := h; l >= 0; l-- {
			best, cut, gates := count+1, 0, 0
			for t := h; t >= l; t-- {
				sums[t] += delta[l*d+t]
				gates += sums[t]
				if t == l {
					break
				}
				v := dp[l*d+t-1] + dp[t*d+h] + gates
				if v < best || v == best && min(t-l, h+1-t) > min(cut-l, h+1-cut) {
					best, cut = v, t
				}
			}
			if l < h {
				dp[l*d+h], split[l*d+h] = best, cut
			}
		}
	}
	return split, dp[d-1]
}
