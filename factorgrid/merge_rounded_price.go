package factorgrid

import "math/bits"

// A mandatory word is a pair of consecutive nonzeros, including their
// positions and values. Each pair has exactly one separating node in
// every tree. Subtract its contribution to the sweep when j enters,
// then pay for it just once outside the DP. A restore-only event has
// remove == -1, so this sweep must NOT use mergeSweep.advance.
func roundedSweep(d, r int, entries []mergeEntry, visit func(int, int, int, bool)) (mergeSweep, int, bool) {
	z := mergeSweep{d: d, delta: make([]int, d*d), head: make([]int, d)}
	change := func(h, remove, restore int) {
		z.changes = append(z.changes, mergeChange{z.head[h], remove, restore})
		z.head[h] = len(z.changes)
	}
	mandatory, occurrences := 0, 0
	length := make([]int, r)
	fresh := false
	mergeScan(d, r, entries, false, func(a, c, b int) {
		z.delta[c*d+a]++
		if b < d {
			change(b, c*d+a, -1)
		}
	}, func(i, j, diff int) {
		if diff > i {
			mandatory++
			z.delta[i*d+j]--
			change(j, -1, i*d+i)
		}
	}, func(id, prev, diff int, end bool) {
		// Count adjacent pairs once per distinct full word. Equal
		// histories with a later continuation may be interleaved.
		out := entries[id].out
		if diff > 0 {
			fresh = true
		}
		if end && fresh {
			occurrences += length[out]
			fresh = false
		}
		length[out]++
		if visit != nil {
			visit(id, prev, diff, end)
		}
	})
	if occurrences == mandatory {
		// No distinct full words share a pair. Every residual price
		// is zero, so skip the reverse scan, index and search trees.
		return mergeSweep{}, mandatory, true
	}
	mergeEvents(d, r, entries, true, func(a, c, b int) {
		a, c, b = d-1-a, d-1-c, d-1-b
		at := -1
		if b >= 0 {
			at = b*d + a
		}
		change(c, a*d+a, at)
	})
	return z, mandatory, false
}

// Use reversed one-based coordinates for the signed suffix sums of
// the visible triangle. The column totals give the price for l == 0.
type roundedPrice struct {
	d        int
	bit, col []int
}

func roundedPrices(d int) roundedPrice {
	return roundedPrice{d, make([]int, (d+1)*(d+1)), make([]int, d)}
}

func (f roundedPrice) add(id, change int) {
	d := f.d
	x, z := id/d, id%d
	f.col[z] += change
	for i := d - x; i <= d; i += i & -i {
		for j := d - z; j <= d; j += j & -j {
			f.bit[i*(d+1)+j] += change
		}
	}
}

func (f roundedPrice) advance(z mergeSweep, h int) {
	for x := 0; x <= h; x++ {
		at := x*z.d + h
		if v := z.delta[at]; v != 0 {
			f.add(at, v)
		}
	}
	for v := z.head[h]; v != 0; {
		e := z.changes[v-1]
		if e.remove >= 0 {
			z.delta[e.remove]--
			f.add(e.remove, -1)
		}
		if e.restore >= 0 {
			z.delta[e.restore]++
			f.add(e.restore, 1)
		}
		v = e.next
	}
}

func (f roundedPrice) line(i, y int) int {
	sum := 0
	for j := y; j > 0; j -= j & -j {
		sum += f.bit[i*(f.d+1)+j]
	}
	return sum
}

func (f roundedPrice) prefix(u, y int) int {
	sum := 0
	for i := u; i > 0; i -= i & -i {
		sum += f.line(i, y)
	}
	return sum
}

// For fixed y = d-k the total prefix is nondecreasing past u = d-l.
// Individual cells need not be positive. Binary lifting returns the
// first index past u reaching target, with its exact price, or d+1.
func (f roundedPrice) rise(u, y, target int) (int, int) {
	a, sum, found := 0, 0, 0
	for jump := 1 << (bits.Len(uint(f.d)) - 1); jump > 0; jump >>= 1 {
		i := a + jump
		if i > f.d {
			continue
		}
		v := sum + f.line(i, y)
		if i <= u || v < target {
			a, sum = i, v
		} else {
			found = v
		}
	}
	return a + 1, found
}
