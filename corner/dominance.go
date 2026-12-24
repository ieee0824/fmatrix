package corner

import (
	"cmp"
	"math"
	"slices"
)

// The first two tests on q and p are p.previous < q.threshold and
// q.lo <= point index < q.hi, with points in opening order. The latter
// represents threshold <= p.start < q.end. Extra tests alternate
// q.next.start < p.end, p.next.start < q.next.end, and so on.
type windowQuery struct {
	tail           []boundary
	threshold      int32
	lo, hi, copies int
}

type windowPoint struct {
	tail     []boundary
	previous int32
	copies   int
}

func (q *windowQuery) key(t int) int32 {
	if t == 0 {
		return q.threshold
	}
	if t&1 != 0 {
		return -q.tail[t/2+1].start
	}
	return q.tail[t/2].end
}
func (p *windowPoint) key(t int) int32 {
	if t == 0 {
		return p.previous
	}
	if t&1 != 0 {
		return -p.tail[t/2].end
	}
	return p.tail[t/2].start
}

func addPairs(total uint64, a, b int) uint64 {
	return total + mulLimit(uint64(a), uint64(b), math.MaxUint64-total)
}

func combinePairs(a, b uint64) uint64 { return a + min(b, ^a) }

// Every query and point carries the multiplicity of its whole
// schedule. The two permutations below can be changed independently.
// No dimension needs a new sorted copy of either list.
type dominance struct {
	q    []windowQuery
	p    []windowPoint
	tree latestTree
}

// Input indices identify items with all the coordinates needed to
// evaluate key(t). The order of indices *within* x and y is expendable.
func (d *dominance) count(x, y []int, t int) uint64 {
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	if smallWindowJoin(x, y) {
		return d.direct(x, y, t)
	}
	slices.SortFunc(x, func(a, b int) int { return cmp.Compare(d.q[a].key(t), d.q[b].key(t)) })
	slices.SortFunc(y, func(a, b int) int { return cmp.Compare(d.p[a].key(t), d.p[b].key(t)) })
	if t == 0 {
		return d.sweep(x, y)
	}
	return d.split(x, y, t)
}

// Descend within one sorted dimension. Left points vs right queries
// always pass the strict test. Right points vs left queries never pass.
// Solve both same-half problems *before* reordering the cross subsets.
func (d *dominance) split(x, y []int, t int) uint64 {
	if len(x) == 0 || len(y) == 0 || d.p[y[0]].key(t) >= d.q[x[len(x)-1]].key(t) {
		return 0
	}
	if d.p[y[len(y)-1]].key(t) < d.q[x[0]].key(t) {
		return d.count(x, y, t-1)
	}
	if smallWindowJoin(x, y) {
		return d.direct(x, y, t)
	}
	var a, b int
	if len(x) >= len(y) {
		a = len(x) / 2
		key := d.q[x[a]].key(t)
		b, _ = slices.BinarySearchFunc(y, key, func(j int, k int32) int { return cmp.Compare(d.p[j].key(t), k) })
	} else {
		b = len(y) / 2
		key := d.p[y[b]].key(t)
		// The first query strictly greater than the pivot. Equal
		// queries cannot accept a point equal to the pivot.
		a, _ = slices.BinarySearchFunc(x, key, func(i int, k int32) int {
			if d.q[i].key(t) <= k {
				return -1
			}
			return 1
		})
	}
	low := d.split(x[:a], y[:b], t)
	high := d.split(x[a:], y[b:], t)
	cross := d.count(x[a:], y[:b], t-1)
	return combinePairs(combinePairs(low, high), cross)
}

// Sweep previous starts. Only points with previous < threshold enter
// the Fenwick tree, which is keyed by their original opening rank.
// Every inserted weight is removed before the next subproblem.
func (d *dominance) sweep(x, y []int) uint64 {
	var count uint64
	at := 0
	for _, i := range x {
		q := &d.q[i]
		for at < len(y) && d.p[y[at]].previous < q.threshold {
			j := y[at]
			d.tree.add(j+1, d.p[j].copies)
			at++
		}
		count = addPairs(count, q.copies, d.tree.before(q.hi)-d.tree.before(q.lo))
	}
	for _, j := range y[:at] {
		d.tree.add(j+1, -d.p[j].copies)
	}
	return count
}

func smallWindowJoin(x, y []int) bool {
	return len(x) <= 3 || len(y) <= 3 || len(x) <= 16 && len(y) <= 16
}

func (d *dominance) direct(x, y []int, t int) uint64 {
	var count uint64
	for _, i := range x {
		q := &d.q[i]
		n := 0
		for _, j := range y {
			if j < q.lo || j >= q.hi {
				continue
			}
			p := &d.p[j]
			if p.previous >= q.threshold {
				continue
			}
			w := t
			for w > 0 && p.key(w) < q.key(w) {
				w--
			}
			if w == 0 {
				n += p.copies
			}
		}
		count = addPairs(count, q.copies, n)
	}
	return count
}
