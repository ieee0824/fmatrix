package residual

import "math/bits"

// Mul writes the full dense result. work and marks must contain at
// least WorkFloats floats and ScratchWords uint64s respectively. They
// need not be initialized. Use disjoint inputs for all three slices.
func (q *StateProduct) Mul(c, work []float32, marks []uint64) {
	p, n := q.left, q.n
	if len(c) != p.m*n || len(work) < q.WorkFloats() || len(marks) < q.ScratchWords() {
		panic(ErrShape)
	}
	marks = marks[:q.ScratchWords()]
	work = work[:q.WorkFloats()]
	var live []float32
	for i, mid := range p.split {
		d := c[i*n : (i+1)*n]
		updates := p.entries[p.offset[i]:mid]
		points := p.entries[mid:p.offset[i+1]]
		if len(points) == 0 {
			// This output is also the next state. No separate copy.
			q.accumulate(d, live, d, marks, updates)
			live = d
			continue
		}
		if len(updates) != 0 {
			// The uninitialized output is available as temporary storage
			// even when the persistent row is itself overwritten.
			q.accumulate(work, live, d, marks, updates)
			live = work
		}
		q.accumulate(d, live, d, marks, points)
	}
}

// Visit yields every result row in order, with O(n) total workspace.
// Give it two disjoint n-float slices and ScratchWords words. The row
// is read-only and valid only during the callback. A false result from
// yield stops the iteration immediately and Visit returns false.
func (q *StateProduct) Visit(row, state []float32, marks []uint64, yield func(int, []float32) bool) bool {
	p, n := q.left, q.n
	if len(row) < n || len(state) < n || len(marks) < q.ScratchWords() || yield == nil {
		panic(ErrShape)
	}
	row, state, marks = row[:n:n], state[:n:n], marks[:q.ScratchWords()]
	clear(state)
	for i, mid := range p.split {
		if p.offset[i] != mid {
			q.accumulate(state, state, row, marks, p.entries[p.offset[i]:mid])
		}
		out := state
		if mid != p.offset[i+1] {
			q.accumulate(row, state, row, marks, p.entries[mid:p.offset[i+1]])
			out = row
		}
		if !yield(i, out) {
			return false
		}
	}
	return true
}

// Compute dst = base + x*B. base may be nil (all zeros) or dst.
// temp may alias dst only when dst is distinct from base.
// B's persistent changes are prefixed before its point corrections.
func (q *StateProduct) accumulate(dst, base, temp []float32, marks []uint64, x []entry) {
	if len(x) == 0 {
		fill(dst, base, 0, q.n, 0, false)
		return
	}
	start := 0
	var v float32
	if q.uniform {
		for _, e := range x {
			h := q.offset[e.j]
			if h < q.split[e.j] {
				v += float32(e.x * q.entries[h].x)
			}
		}
	} else if len(x) == 1 {
		e := x[0]
		for _, r := range q.entries[q.offset[e.j]:q.split[e.j]] {
			j := int(r.j)
			if start < j {
				fill(dst, base, start, j, v, false)
			}
			v += float32(e.x * r.x)
			start = j
		}
	} else {
		clear(marks)
		for _, e := range x {
			for _, r := range q.entries[q.offset[e.j]:q.split[e.j]] {
				t := r.j
				w, bit := t>>6, uint64(1)<<(t&63)
				d := float32(e.x * r.x)
				if marks[w]&bit == 0 {
					marks[w] |= bit
					temp[t] = d
				} else {
					temp[t] += d
				}
			}
		}
		for w, u := range marks {
			for ; u != 0; u &= u - 1 {
				j := 64*w + bits.TrailingZeros64(u)
				if start < j {
					fill(dst, base, start, j, v, false)
				}
				v += temp[j]
				start = j
			}
		}
	}
	fill(dst, base, start, q.n, v, false)
	for _, e := range x {
		for _, r := range q.entries[q.split[e.j]:q.offset[e.j+1]] {
			dst[r.j] += float32(e.x * r.x)
		}
	}
}
