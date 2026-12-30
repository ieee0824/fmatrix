package factorgrid

// Half-open intervals [l,h) split before k. Every price here is *excess*:
// the number of distinct restrictions nonzero on both sides, less the
// number of distinct consecutive nonzero pair types crossing this cut.
// Add base just once at the root.
type mergeBandPrice struct {
	b, base     int
	left, right []mergeBandRange // large left / large right child
	full        []int            // excess on [0,d) at each k
}

type mergeBandRange struct{ lo, hi int }

// At least one child must be large (length >= b). The other child's
// length, capped at b, indexes the row of the large child. When both
// are large the lower price sees b+b leaves, the upper price sees all d.
func (p mergeBandPrice) price(l, k, h int) (lo, hi int) {
	a, c := k-l, h-k
	if a >= p.b {
		if c >= p.b {
			return p.left[k*p.b+p.b-1].lo, p.full[k]
		}
		x := p.left[k*p.b+c-1]
		return x.lo, x.hi
	}
	x := p.right[k*p.b+a-1]
	return x.lo, x.hi
}

// Check products in this order before allocating, even with 32-bit int.
// The caller must also enforce its own work budget. Once d*b is bounded,
// uint64(d)*uint64(b)*uint64(b) cannot overflow. A single price is <= s,
// but a sum of upper prices can exceed s: use int64 for the outer DP.
func mergeBandPriceFits(d, r, b, s int) bool {
	return b >= 2 && d >= b && min(r, s) >= 0 && max(d, r, s) <= linearMax &&
		uint64(d)*uint64(b) <= uint64(linearMax)/4
}

// At the current inclusive end h, an update at (x,z) contributes for
// l <= x and k <= z <= h. Keep a sum at z for l=0, and store (x,z) only
// within the diagonal band. The last lane encodes all more distant x.
// Stride 1 needs just the sums, as used by the reversed prefix sweep.
type mergeBandSweep struct {
	stride            int
	delta, sums, head []int
	changes           []mergeChange
}

func newMergeBandSweep(d, width int) mergeBandSweep {
	q := mergeBandSweep{stride: width + 1, sums: make([]int, d), head: make([]int, d)}
	if width > 0 {
		q.delta = make([]int, d*q.stride)
	}
	return q
}

func (q *mergeBandSweep) id(x, z int) int {
	return z*q.stride + min(z-x, q.stride-1)
}

func (q *mergeBandSweep) add(id, v int) {
	if id < 0 {
		return
	}
	q.sums[id/q.stride] += v
	if q.delta != nil {
		q.delta[id] += v
	}
}

func (q *mergeBandSweep) change(h, remove, restore int) {
	if h < len(q.head) && remove != restore {
		q.changes = append(q.changes, mergeChange{q.head[h], remove, restore})
		q.head[h] = len(q.changes)
	}
}

func (q *mergeBandSweep) advance(h int) {
	for i := q.head[h]; i != 0; {
		e := q.changes[i-1]
		q.add(e.remove, -1)
		q.add(e.restore, 1)
		i = e.next
	}
}

// Preconditions: mergeBandPriceFits, arbitrary order, in-range distinct
// nonzero coordinates. small(l,k,h,g) receives all and only splits with
// both children shorter than b, by increasing h, decreasing l, decreasing
// k. The callback can compute the exact small intervals and the seeds
// online. Time O(s+r+d*b*b), space O(s+r+d*b), s=len(entries).
func mergeBandPrices(d, r, b int, entries []mergeEntry, small func(l, k, h, g int)) mergeBandPrice {
	p := mergeBandPrice{
		b:     b,
		left:  make([]mergeBandRange, d*b),
		right: make([]mergeBandRange, d*b),
		full:  make([]int, d),
	}
	f := newMergeBandSweep(d, min(d, 2*b))
	t := newMergeBandSweep(d, 0)
	for _, reverse := range []bool{false, true} {
		q, opposite := &f, &t
		if reverse {
			q, opposite = opposite, q
		}
		mergeHistory(d, r, entries, reverse, func(a, c, next int) {
			// A record at a is invisible before h=a, and expires
			// as soon as the next nonzero enters the restriction.
			id := q.id(c, a)
			q.add(id, 1)
			q.change(next, id, -1)

			// In mirrored coordinates subtract a right-only record
			// at z exactly when d-1-next < l <= z.
			z, restore := d-1-a, -1
			if next < d {
				restore = opposite.id(d-1-next, z)
			}
			opposite.change(d-1-c, opposite.id(z, z), restore)
		}, func(i, j, h int) {
			if h <= i {
				return // this pair type was already counted
			}
			if !reverse {
				p.base++
			}
			// Subtract once for l <= i < k <= j <= current end.
			// The negative at j is invisible before the end reaches
			// j. From that same end the positive cancels it at k<=i.
			q.add(q.id(i, j), -1)
			q.change(j, -1, q.id(i, i))
		})
	}

	col := make([]int, b)
	for h := range d {
		f.advance(h)
		t.advance(h)
		u, v := 0, 0
		for k := h; k > 0 && h-k < b; k-- {
			u += f.sums[k]
			v += t.sums[k]
			p.left[k*b+(h-k)].hi = u
			p.right[(d-k)*b+(h-k)].hi = v
		}
		// l >= h+1-2b, so a discarded update with z-x >= 2b has
		// x < l for every z <= h. Accumulate also at k=l: its
		// diagonal term is needed when l decreases again.
		clear(col)
		for l := h; l >= max(0, h+1-2*b); l-- {
			g := 0
			for k := h; k >= max(l, h+1-b); k-- {
				col[h-k] += f.delta[k*f.stride+(k-l)]
				g += col[h-k]
				a := k - l
				switch {
				case a == 0 || a > b:
					continue
				case a == b:
					p.left[k*b+(h-k)].lo = g
				case h+1-k == b:
					p.right[k*b+(a-1)].lo = g
				default:
					small(l, k, h+1, g)
				}
			}
		}
	}
	for k, g := d-1, 0; k > 0; k-- {
		g += f.sums[k]
		p.full[k] = g
	}
	return p
}
