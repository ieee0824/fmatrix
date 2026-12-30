package factorgrid

import "math/bits"

// P and Q are precisions, not exponents. The input has the same
// nonzero, distinct-coordinate precondition as mergeIntervals.
// This bounds indexes and single allocations, not physical RAM.
func roundedFits(d, r, s, P, Q int) bool {
	if d < 1 || r < 0 || s < 0 || max(d, r, s) > linearMax {
		return false
	}
	return P > 0 && P&(P-1) == 0 && Q > 0 && Q&(Q-1) == 0 &&
		uint64(d)*uint64(d) <= uint64(linearMax) &&
		uint64(s) <= uint64(d)*uint64(r)
}

func roundedStep(x, p int) int {
	return 1 << max(0, bits.Len(uint(x))-1-p)
}

func roundedDown(x, p int) int {
	return x & -roundedStep(x, p)
}

// roundedIntervals returns cuts with inclusive upper endpoints, a lower
// bound on the minimum addition count, and the true count for those cuts.
// A nil split reports an invalid size or precision. Neither coefficients
// nor program values are rounded. See docs/MERGE_ROUNDED.md.
func roundedIntervals(d, r int, entries []mergeEntry, P, Q int) (split []int, lower, actual int) {
	return roundedSolve(d, r, entries, P, Q, nil)
}

// roundedTagged issues exactly the same global symbols as mergeTagged,
// independently of the precision and of which cuts the planner chooses.
func roundedTagged(d int, entries []mergeEntry, id []int, next, P, Q int) (split []int, lower, actual, last int) {
	if !roundedFits(d, len(id), len(entries), P, Q) || next < 0 || next > maxBandInt-len(entries) {
		return nil, 0, 0, next
	}
	clear(id)
	split, lower, actual = roundedSolve(d, len(id), entries, P, Q, func(i, prev, h int, end bool) {
		if h > 0 {
			next++
		}
		if end {
			id[entries[i].out] = next
		}
	})
	return split, lower, actual, next
}

// Store the monotone estimate B[l,h] above the diagonal and the exact
// cost W[l,h] of the selected tree below it. Both vanish at a leaf.
type roundedPlan struct {
	d, p, q int
	split   []int
	table   []int
}

func roundedSolve(d, r int, entries []mergeEntry, P, Q int, visit func(int, int, int, bool)) ([]int, int, int) {
	if !roundedFits(d, r, len(entries), P, Q) {
		return nil, 0, 0
	}
	z := roundedPlan{
		d: d, p: bits.TrailingZeros(uint(P)), q: bits.TrailingZeros(uint(Q)),
		split: make([]int, d*d),
	}
	if len(entries) == 0 {
		z.balanced()
		return z.split, 0, 0
	}
	if uint64(len(entries)) == uint64(d)*uint64(r) {
		z.table = make([]int, d*d)
		mandatory := z.dense(r, entries, visit)
		return z.split, max(mandatory, z.table[d-1]), z.table[(d-1)*d]
	}
	sweep, mandatory, free := roundedSweep(d, r, entries, visit)
	if free {
		z.balanced()
		return z.split, mandatory, mandatory
	}
	z.table = make([]int, d*d)
	z.sparse(sweep)
	return z.split, mandatory + z.table[d-1], mandatory + z.table[(d-1)*d]
}

func (z roundedPlan) balanced() {
	for h := 1; h < z.d; h++ {
		for l := 0; l < h; l++ {
			z.split[l*z.d+h] = (l + h + 2) / 2
		}
	}
}

type roundedBest struct {
	l, h, score, cut int
}

// For equal prices prefer the more balanced cut, then the larger cut,
// matching solveMergeDP's descending scan when rounding is exact.
func (b *roundedBest) offer(k, score int) {
	if score > b.score {
		return
	}
	if score == b.score {
		a := min(k-b.l, b.h+1-k)
		t := min(b.cut-b.l, b.h+1-b.cut)
		if a < t || a == t && k <= b.cut {
			return
		}
	}
	b.cut, b.score = k, score
}

func (z roundedPlan) commit(b roundedBest, exactPrice int) {
	l, h, k, d := b.l, b.h, b.cut, z.d
	z.split[l*d+h] = k
	// Closing under inclusion strengthens the bound. Always reconstruct
	// from the minimizing cut, never from an interval used for closure.
	z.table[l*d+h] = max(b.score, z.table[(l+1)*d+h], z.table[l*d+h-1])
	z.table[h*d+l] = z.table[(k-1)*d+l] + z.table[h*d+k] + exactPrice
}

// In a fully dense matrix every cut costs exactly the number of distinct
// words on [l,h]. Retain that cost without rounding. Here B and W count
// all additions, not just the excess over the mandatory pairs.
func (z roundedPlan) dense(r int, entries []mergeEntry, visit func(int, int, int, bool)) int {
	d, mandatory := z.d, 0
	// A forward history ending at h expires at h+1. Use the free lower
	// triangle of split as the histogram, and clear it when consumed.
	mergeScan(d, r, entries, false, func(h, c, next int) {
		z.split[h*d+c]++
	}, func(i, j, diff int) {
		if diff > i {
			mandatory++
		}
	}, visit)
	for h := range d {
		price := z.split[h*d+h]
		z.split[h*d+h] = 0
		for l := h - 1; l >= 0; l-- {
			price += z.split[h*d+l]
			z.split[h*d+l] = 0
			b := roundedBest{l, h, maxBandInt, 0}
			// Within one rounded short-child plateau the longest
			// short child minimizes the unrounded long-child cost.
			length := h + 1 - l
			z.plateaus(&b, true, length/2)
			z.plateaus(&b, false, (length-1)/2)
			b.score += price
			z.commit(b, price)
		}
	}
	return mandatory
}

func (z roundedPlan) plateaus(b *roundedBest, leftShort bool, limit int) {
	d, l, h := z.d, b.l, b.h
	short := func(n int) int {
		if leftShort {
			return roundedDown(z.table[l*d+l+n-1], z.q)
		}
		return roundedDown(z.table[(h+1-n)*d+h], z.q)
	}
	for a := 1; a <= limit; {
		c := short(a)
		// Doubling from the first cut costs O(log(1+run length)).
		// In particular a sequence of distinct values costs linear time.
		lo, hi := a, a+1
		for hi <= limit && short(hi) == c {
			lo, hi = hi, a+2*(hi-a)
		}
		hi = min(hi, limit+1)
		for hi-lo > 1 {
			m := (lo + hi) / 2
			if short(m) == c {
				lo = m
			} else {
				hi = m
			}
		}
		if leftShort {
			b.offer(l+lo, c+z.table[(l+lo)*d+h])
		} else {
			b.offer(h+1-lo, c+z.table[l*d+h-lo])
		}
		a = hi
	}
}
