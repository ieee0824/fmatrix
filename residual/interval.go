package residual

import "math/bits"

// Intervals is a read-only depth-first schedule of a plan's right
// forest. Every subtree corresponds to one half-open interval. Entries
// are signed so that the transformed links all have multiplier +1.
type Intervals struct {
	p         *Plan
	rank, end []uint32
	at        []int32
	depth     int
	linear    bool
	positive  bool
}

type pending struct {
	end      uint32
	previous float32
}

// Work is mutable, caller-owned scratch for Intervals.Mul.
type Work struct {
	marks []uint64
	stack []pending
}

// Intervals computes a schedule in O(n) time without recursion, even
// for a single n-column chain. The factors themselves are shared.
func (p *Plan) Intervals() *Intervals {
	n := p.n
	q := &Intervals{p: p, rank: make([]uint32, n), end: make([]uint32, n), at: make([]int32, n), linear: true, positive: true}
	// Vertices in this traversal are 1-based, with virtual root 0.
	head, next := make([]int, n+1), make([]int, n+1)
	for v := n; v >= 1; v-- {
		link := int(p.right.parent[v-1])
		u := max(link, -link)
		next[v] = head[u]
		head[u] = v
	}
	var cursor uint32
	depth := 0
	for v := head[0]; v != 0; {
		link := int(p.right.parent[v-1])
		parent := max(link, -link)
		neg := link < 0
		if parent != 0 && q.at[q.rank[parent-1]] < 0 {
			neg = !neg
		}
		index := int32(v)
		if neg {
			index = -index
			q.positive = false
		}
		q.at[cursor] = index
		q.rank[v-1] = cursor
		if int(cursor) != v-1 {
			q.linear = false
		}
		cursor++
		depth++
		q.depth = max(q.depth, depth)
		if head[v] != 0 {
			v = head[v]
			continue
		}
		for v != 0 {
			q.end[q.rank[v-1]] = cursor
			depth--
			if next[v] != 0 {
				v = next[v]
				break
			}
			up := int(p.right.parent[v-1])
			v = max(up, -up)
		}
	}
	return q
}

// IndexBytes and WorkBytes count auxiliary array payloads, excluding
// the original plan and the output.
func (q *Intervals) IndexBytes() int64 { return 12 * int64(q.p.n) }
func (q *Intervals) WorkBytes() int64  { return 8 * (int64(q.depth) + int64(1+(q.p.n-1)/64)) }
func (q *Intervals) NewWork() *Work {
	return &Work{make([]uint64, 1+(q.p.n-1)/64), make([]pending, q.depth)}
}

func (q *Intervals) emit(d, base []float32, neg bool, lo, hi uint32, v float32) {
	if lo >= hi {
		return
	}
	if q.linear && q.positive {
		fill(d, base, int(lo), int(hi), v, neg)
		return
	}
	if q.positive && base != nil && !neg {
		for _, j := range q.at[lo:hi] {
			d[j-1] = base[j-1] + v
		}
		return
	}
	for _, j := range q.at[lo:hi] {
		a := v
		if j < 0 {
			a = -a
			j = -j
		}
		if base != nil {
			if neg {
				a -= base[j-1]
			} else {
				a += base[j-1]
			}
		}
		d[j-1] = a
	}
}

// Mul sweeps only the marked subtree entrances and their exits. On
// exit restore a saved value instead of subtracting a rounded prefix.
// The output is written in the original order, including permutations.
func (q *Intervals) Mul(c []float32, w *Work) {
	p := q.p
	words := 1 + (p.n-1)/64
	if len(c) != p.m*p.n || w == nil || len(w.marks) < words || len(w.stack) < q.depth {
		panic(ErrShape)
	}
	marks := w.marks[:words]
	l, r, n := &p.left, &p.right, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		d := c[i*n : (i+1)*n]
		clear(marks)
		for a := l.offset[i]; a < l.offset[i+1]; a++ {
			t, x := l.index[a], l.value[a]
			for b := r.offset[t]; b < r.offset[t+1]; b++ {
				j := r.index[b]
				rank := q.rank[j]
				mask := uint64(1) << (rank & 63)
				if marks[rank>>6]&mask == 0 {
					d[j] = x * r.value[b]
					marks[rank>>6] |= mask
				} else {
					d[j] += x * r.value[b]
				}
			}
		}
		link := l.parent[i]
		base := parentRow(c, n, link)
		if link > 0 && !q.linear && q.positive && q.oneSubtree(d, base, marks) {
			continue
		}
		top := 0
		var begin uint32
		var v float32
		for k, u := range marks {
			for ; u != 0; u &= u - 1 {
				at := uint32(k*64 + bits.TrailingZeros64(u))
				for top > 0 && w.stack[top-1].end <= at {
					top--
					stop := w.stack[top]
					q.emit(d, base, link < 0, begin, stop.end, v)
					begin, v = stop.end, stop.previous
				}
				q.emit(d, base, link < 0, begin, at, v)
				w.stack[top] = pending{q.end[at], v}
				top++
				j := q.at[at]
				if j > 0 {
					v += d[j-1]
				} else {
					v -= d[-j-1]
				}
				begin = at
			}
		}
		for top > 0 {
			top--
			stop := w.stack[top]
			q.emit(d, base, link < 0, begin, stop.end, v)
			begin, v = stop.end, stop.previous
		}
		q.emit(d, base, link < 0, begin, uint32(n), v)
	}
}

// A uniform contribution plus one subtree needs only two levels.
// Scanning inverse ranks in storage order avoids a scattered write to
// every column. A third event returns to the general subtree sweep.
func (q *Intervals) oneSubtree(d, base []float32, marks []uint64) bool {
	var points [2]uint32
	count := 0
	for w, u := range marks {
		for ; u != 0; u &= u - 1 {
			if count == 2 {
				return false
			}
			points[count] = uint32(w*64 + bits.TrailingZeros64(u))
			count++
		}
	}
	if count == 0 {
		copy(d, base)
		return true
	}
	var outside float32
	if count == 2 {
		if points[0] != 0 || int(q.end[0]) != len(d) {
			return false
		}
		outside = d[q.at[0]-1]
	}
	lo := points[count-1]
	width := q.end[lo] - lo
	inside := outside + d[q.at[lo]-1]
	if int(width) == len(d) {
		addScalar(d, base, inside)
		return true
	}
	for j := vectorInterval(d, base, q.rank, lo, width, inside, outside); j < len(d); j++ {
		v := outside
		if q.rank[j]-lo < width {
			v = inside
		}
		d[j] = base[j] + v
	}
	return true
}
