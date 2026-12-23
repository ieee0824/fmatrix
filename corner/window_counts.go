package corner

import (
	"math"
	"slices"
)

func groupedSize(groups []schedule) int {
	n := 0
	for _, g := range groups {
		n += len(g.times)
	}
	return n
}

// CountWindows returns incidence and counts of optional-center windows
// through length limit, stopping at the first all-zero window. Pass
// the slice directly to Incidence.WindowBounds. Use a small nonnegative
// limit: each extra length adds a dimension to the range search.
//
// With z changes and fixed K = limit this costs O(z log^(K+1)(z+1))
// time and O(z) words. Identical schedules of level boundaries are
// coalesced, regardless of their owners' amplitudes. With few remaining
// intersections, a bounded scan replaces the multidimensional search.
func CountWindows(a, b *Matrix, limit int) (Incidence, []Window, error) {
	if err := compatible(a, b); err != nil {
		return Incidence{}, nil, err
	}
	if limit < 0 {
		return Incidence{}, nil, ErrWindow
	}
	if len(a.data) == 0 || len(b.data) == 0 {
		return Incidence{}, make([]Window, min(limit, 1)), nil
	}
	left := schedules(a.data, a.m, a.n)
	right := schedules(timeOrder(b.data, b.n), b.n, a.n)
	size := max(groupedSize(left), groupedSize(right))
	c := windowCounter{dominance: dominance{
		q: make([]windowQuery, 0, size), p: make([]windowPoint, 0, size), tree: make(latestTree, size+1),
	}}
	l, lc := c.direction(left, right, true, limit)
	r, rc := c.direction(right, left, false, limit)
	s := Incidence{combinePairs(l, r), lc[0], rc[0]}
	if math.MaxUint64-s.Left <= s.Right {
		return s, nil, ErrWindow
	}
	// Directional counts omit trailing zeros. Include a final zero
	// when available: it certifies that the interval has collapsed.
	w := make([]Window, min(limit, max(len(lc), len(rc))))
	for i, v := range lc[1:] {
		w[i].Left = v
	}
	for i, v := range rc[1:] {
		w[i].Right = v
	}
	return s, w, nil
}

type windowCounter struct {
	dominance
	x, y []int
}

func (c *windowCounter) opening(t int32) int {
	i, _ := slices.BinarySearchFunc(c.p, t, func(p windowPoint, v int32) int { return int(p.tail[0].start - v) })
	return i
}

func (c *windowCounter) direction(left, right []schedule, ties bool, limit int) (uint64, []uint64) {
	c.p, c.q = c.p[:0], c.q[:0]
	for _, s := range right {
		prev := int32(-1)
		for i, b := range s.times {
			c.p = append(c.p, windowPoint{s.times[i:], prev, s.copies})
			prev = b.start
		}
	}
	slices.SortFunc(c.p, func(a, b windowPoint) int { return int(a.tail[0].start - b.tail[0].start) })
	// Before the Fenwick sweeps, use its storage for prefix counts.
	for i, p := range c.p {
		c.tree[i+1] = c.tree[i] + p.copies
	}
	var edges, grouped uint64
	for _, s := range left {
		for i, b := range s.times {
			t := b.start
			if !ties {
				t++
			}
			lo, hi := c.opening(t), c.opening(b.end)
			if lo == hi {
				continue
			}
			edges = addPairs(edges, s.copies, c.tree[hi]-c.tree[lo])
			grouped = addCount(grouped, hi-lo)
			c.q = append(c.q, windowQuery{s.times[i:], t, lo, hi, s.copies})
		}
	}
	clear(c.tree)
	if grouped <= 4*uint64(len(c.p)+len(c.q)) {
		return edges, c.scan(limit)
	}
	return edges, c.search(limit)
}

// Inspect only openings inside the current parent. A failed comparison
// also rules out every longer window with that starting pair.
func (c *windowCounter) scan(limit int) []uint64 {
	total := []uint64{0}
	for _, q := range c.q {
		for _, p := range c.p[q.lo:q.hi] {
			if p.previous >= q.threshold {
				continue
			}
			total[0] = addPairs(total[0], q.copies, p.copies)
			for t := 1; t <= limit && (t+1)/2 < len(q.tail) && t/2 < len(p.tail); t++ {
				if p.key(t) >= q.key(t) {
					break
				}
				if len(total) == t {
					total = append(total, 0)
				}
				total[t] = addPairs(total[t], q.copies, p.copies)
			}
		}
	}
	return total
}

func (c *windowCounter) search(limit int) []uint64 {
	if c.x == nil {
		c.x, c.y = make([]int, cap(c.q)), make([]int, cap(c.p))
	}
	x, y := c.x[:len(c.q)], c.y[:len(c.p)]
	for i := range x {
		x[i] = i
	}
	for j := range y {
		y[j] = j
	}
	total := []uint64{c.count(x, y, 0)}
	for t := 1; t <= limit; t++ {
		// At odd lengths one more parent-side interval is needed.
		// At even lengths it is the child side that must extend.
		if t&1 != 0 {
			n := 0
			for _, i := range x {
				if len(c.q[i].tail) > t/2+1 {
					x[n] = i
					n++
				}
			}
			x = x[:n]
		} else {
			n := 0
			for _, j := range y {
				if len(c.p[j].tail) > t/2 {
					y[n] = j
					n++
				}
			}
			y = y[:n]
		}
		count := c.count(x, y, t)
		if count == 0 {
			break
		}
		total = append(total, count)
	}
	return total
}
