package corner

import "unsafe"

// A level is a nonzero constant half-open interval. Sum is the
// integral strictly before from, including all earlier intervals of
// this owner. It is well defined even when the intervals have gaps.
type level struct {
	from, to, owner int32
	value, sum      int64
}

func (x *level) integral(t int32) int64 {
	return x.sum + x.value*int64(min(t, x.to)-x.from)
}

// src is sorted by inner coordinate, then owner. Return the nonzero
// levels in start order, and a permutation into end order.
func levels(src []Entry, owners, k int) ([]level, []int) {
	active := make([]int, owners)
	total := make([]int64, owners)
	runs := make([]level, 0, len(src))
	ends := make([]int, 0, len(src))
	for _, e := range src {
		y := e.Value
		if prev := active[e.Col]; prev != 0 {
			x := &runs[prev-1]
			x.to = e.Row
			total[e.Col] = x.integral(x.to)
			ends = append(ends, prev-1)
			y += x.value
			active[e.Col] = 0
		}
		if y != 0 {
			runs = append(runs, level{from: e.Row, to: int32(k), owner: e.Col, value: y, sum: total[e.Col]})
			active[e.Col] = len(runs)
		}
	}
	for _, v := range active {
		if v != 0 {
			ends = append(ends, v-1)
		}
	}
	return runs, ends
}

const (
	closeRight = iota // at p, right intervals spanning p in increasing end order
	crossStart        // at a, right intervals spanning a in decreasing start order
	firstStart        // at a, first start per column at or after a
	lastStart         // at b, last start per column strictly before b
	histories
)

func ascending(t int32) uint32  { return uint32(t) + 1 }
func descending(t int32) uint32 { return ^uint32(t) }

type leftLevel struct {
	level
	head [histories]int
}

// StarPlan integrates the later-ending constant interval at the
// first still-uncovered overlap of each row/column pair. It stores no
// products of values from opposite operands and can emit rows in order.
type StarPlan struct {
	m, k, n int
	left    []leftLevel
	right   []level
	index   [histories]history
}

// PrepareStars constructs four partially persistent lists of right
// intervals. Each query only visits the owners whose intervals matter.
// This trades larger linear-size indexes for fewer mixed products.
func PrepareStars(a, b *Matrix) (*StarPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	p := &StarPlan{m: a.m, k: a.n, n: b.n}
	if len(a.data) == 0 || len(b.data) == 0 {
		return p, nil
	}
	x, xe := levels(timeOrder(a.data, p.k), p.m, p.k)
	y, ye := levels(b.data, p.n, p.k)
	p.right = y
	owners := make([]int, len(y))
	for i := range y {
		owners[i] = int(y[i].owner)
	}
	snap := make([][histories]int, len(x))
	// A. Move backwards. At a left end p keep s < p < r, ordered
	// by increasing r. The next interval of this row uses this head.
	active := newBuilder(p.n, owners)
	r, s := len(y), len(y)
	for h := len(xe) - 1; h >= 0; h-- {
		i := xe[h]
		at := x[i].to
		v := descending(at)
		for r > 0 && y[ye[r-1]].to > at {
			r--
			active.insert(ye[r], v)
		}
		for s > 0 && y[s-1].from >= at {
			s--
			active.removeItem(s, v)
		}
		snap[i][closeRight] = active.head
	}
	p.index[closeRight] = active.nodes
	// B. Move forwards. At a left start a keep s < a < r, ordered
	// by decreasing s. No point-sized intersection can enter the set.
	active = newBuilder(p.n, owners)
	r, s = 0, 0
	for i := range x {
		at := x[i].from
		v := ascending(at)
		for s < len(y) && y[s].from < at {
			active.insert(s, v)
			s++
		}
		for r < len(y) && y[ye[r]].to <= at {
			active.removeItem(ye[r], v)
			r++
		}
		snap[i][crossStart] = active.head
	}
	p.index[crossStart] = active.nodes
	// C and D. Moving an owner to the front retains respectively
	// the earliest upcoming and most recent past start in that column.
	active = newBuilder(p.n, owners)
	s = len(y)
	for i := len(x) - 1; i >= 0; i-- {
		at := x[i].from
		for s > 0 && y[s-1].from >= at {
			s--
			active.insert(s, descending(at))
		}
		snap[i][firstStart] = active.head
	}
	p.index[firstStart] = active.nodes
	active = newBuilder(p.n, owners)
	s = 0
	for _, i := range xe {
		at := x[i].to
		for s < len(y) && y[s].from < at {
			active.insert(s, ascending(at))
			s++
		}
		snap[i][lastStart] = active.head
	}
	p.index[lastStart] = active.nodes

	// Stable scatter into output order. Rows with no intervals need
	// no retained pointers. All four snapshots move with each level.
	offsets := make([]int, p.m)
	for i := range x {
		offsets[x[i].owner]++
	}
	at := 0
	for i, count := range offsets {
		offsets[i], at = at, at+count
	}
	p.left = make([]leftLevel, len(x))
	for i, v := range x {
		p.left[offsets[v.owner]] = leftLevel{v, snap[i]}
		offsets[v.owner]++
	}
	return p, nil
}

// Dims reports the logical dimensions of A and B.
func (p *StarPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// Bytes counts all retained backing arrays, including unused capacity.
func (p *StarPlan) Bytes() int64 {
	size := int64(cap(p.left))*int64(unsafe.Sizeof(leftLevel{})) +
		int64(cap(p.right))*int64(unsafe.Sizeof(level{}))
	for _, x := range p.index {
		size += int64(cap(x)) * int64(unsafe.Sizeof(historyNode{}))
	}
	return size
}
