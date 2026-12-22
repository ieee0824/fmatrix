package residual

import "math/bits"

// Rows is an immutable schedule for consuming a dense result one row at
// a time. Paths in storage order require no schedule arrays. Other left
// forests use a traversal that releases the parent on its last use.
type Rows struct {
	p     *Plan
	steps []rowStep
	count int
}

type rowStep struct {
	vertex   uint32
	src, dst uint8
}

// The direct loop reads the old parent at each column before replacing
// it. The bitmap and general loops store EF into the new row first.
func (p *Plan) canOverwrite(i int) bool {
	return p.n == 1 || len(p.reset) > 0 && p.stats.ColLinks == p.n-1 && p.left.offset[i+1]-p.left.offset[i] <= 2
}

// Rows selects an order with the minimum peak number of live rows
// under the single-pass rules described in docs/ROWS.md. It takes O(m)
// time and at most O(m) temporary space without using recursion.
func (p *Plan) Rows() *Rows {
	q := &Rows{p: p, count: 1}
	for i, link := range p.left.parent {
		if link == 0 {
			continue
		}
		if max(link, -link) != int32(i) {
			q.schedule()
			return q
		}
		if !p.canOverwrite(i) {
			q.count = 2
		}
	}
	return q
}

func (q *Rows) schedule() {
	p := q.p
	f := &p.left.forest
	// Vertices are one-based. Vertex zero joins the independent roots.
	m := p.m
	last := make([]int32, m+1)
	need := make([]uint8, m+1)
	for v := 1; v <= m; v++ {
		need[v] = 1
	}
	parent := func(v int32) int32 {
		u := f.parent[v-1]
		return max(u, -u)
	}
	q.count = 1
	for pos := m - 1; pos >= 0; pos-- {
		v := int32(f.vertex(pos) + 1)
		u := parent(v)
		if u == 0 {
			q.count = max(q.count, int(need[v]))
			continue
		}
		big := last[u]
		if big == 0 || need[v] > need[big] {
			last[u] = v
			need[u] = max(need[u], need[v], 1+need[big])
		} else {
			need[u] = max(need[u], 1+need[v])
		}
		if !p.canOverwrite(int(v - 1)) {
			need[u] = max(need[u], 2)
		}
	}
	// Prepend the remaining children to each list. The designated child
	// thus comes last without a comparison sort.
	head, next := append([]int32(nil), last...), make([]int32, m+1)
	for v := int32(m); v > 0; v-- {
		u := parent(v)
		if last[u] != v {
			next[v] = head[u]
			head[u] = v
		}
	}
	// Each extra slot above two requires two disjoint subtrees of
	// the preceding size. The shape bound on m keeps this within 32.
	slots := need
	var used uint64
	q.steps = make([]rowStep, 0, m)
	for v := head[0]; v != 0; {
		i := int(v - 1)
		u := parent(v)
		src := slots[u]
		dst := uint8(bits.TrailingZeros64(^used))
		if u != 0 && next[v] == 0 {
			if p.canOverwrite(i) {
				dst = src
			}
			used &^= 1 << src
		}
		used |= 1 << dst
		slots[v] = dst
		q.steps = append(q.steps, rowStep{uint32(i), src, dst})
		if head[v] != 0 {
			v = head[v]
			continue
		}
		used &^= 1 << dst
		for v != 0 && next[v] == 0 {
			v = parent(v)
		}
		v = next[v]
	}
}

// LiveRows is the number of row buffers in the schedule.
func (q *Rows) LiveRows() int { return q.count }

// BufferLen returns the required number of float32s. ScratchWords gives
// the size of the independent bitmap, in uint64s.
func (q *Rows) BufferLen() int    { return q.count * q.p.n }
func (q *Rows) ScratchWords() int { return q.p.MergeWords() }

// IndexBytes excludes the shared Plan, the workspace and Go headers.
func (q *Rows) IndexBytes() int64 { return 8 * int64(len(q.steps)) }

// Visit emits every original row number exactly once, in dependency
// order. The row is read-only and valid only until yield returns.
// Returning false from yield stops immediately. Visit returns true
// after a full traversal and false if stopped. It allocates nothing.
func (q *Rows) Visit(buffer []float32, scratch []uint64, yield func(int, []float32) bool) bool {
	p, n := q.p, q.p.n
	if len(buffer) < q.BufferLen() || len(scratch) < q.ScratchWords() {
		panic(ErrShape)
	}
	scratch = scratch[:q.ScratchWords()]
	dst := 0
	for pos := range p.m {
		i, src := pos, dst
		if q.steps != nil {
			s := q.steps[pos]
			i, src, dst = int(s.vertex), int(s.src), int(s.dst)
		} else if p.left.parent[i] == 0 {
			dst = 0
		} else if !p.canOverwrite(i) {
			dst ^= 1
		}
		link := p.left.parent[i]
		d := buffer[dst*n : (dst+1)*n : (dst+1)*n]
		var base []float32
		if link != 0 {
			base = buffer[src*n : (src+1)*n]
		}
		switch {
		case n == 1:
			p.singleRow(d, base, i, link < 0)
		case p.canOverwrite(i):
			p.mergeRow(d, base, i, link < 0)
		case len(p.reset) > 0:
			p.markRow(d, base, i, link < 0, scratch)
		default:
			p.denseRow(d, base, i, link < 0)
		}
		if !yield(i, d) {
			return false
		}
	}
	return true
}

// With one column every right list has length at most one. Saving the
// scalar product in a register permits overwriting any parent.
func (p *Plan) singleRow(d, base []float32, i int, neg bool) {
	l, r := &p.left, &p.right
	var v float32
	for a := l.offset[i]; a < l.offset[i+1]; a++ {
		t := l.index[a]
		if h := r.offset[t]; h < r.offset[t+1] {
			v += l.value[a] * r.value[h]
		}
	}
	fill(d, base, 0, 1, v, neg)
}
