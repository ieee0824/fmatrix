package hierarchy

// ExpandTransfers materializes each T as a dense integer matrix.
// This isolates the value of sharing a common sum from the value of
// the recursive partition. It retains the axes and leaf coefficients
// by reference, and its own RetainedBytes counts all reachable data.
func (p *Matrix) ExpandTransfers() *Matrix {
	if p == nil {
		return nil
	}
	q := p.expand()
	return &q
}

func (p *Matrix) expand() Matrix {
	if p.split == nil || p.split.lines[0][0].full != nil {
		return *p
	}
	q, z := *p, *p.split
	for side := range 2 {
		for g := range 2 {
			l := &z.lines[side][g]
			l.materialize(z.b)
			children := make([]Matrix, len(l.children))
			for i := range children {
				children[i] = l.children[i].expand()
			}
			l.children = children
		}
	}
	q.split = &z
	return q
}

// Copy complete rows, then fill in the sparse increments. Each entry
// was checked against the original matrix before materialization.
func (l *line) materialize(b int) {
	m := b / 2
	l.full = make([]int64, b*m*m)
	for q, h := range l.transforms {
		t := l.full[q*m*m:][:m*m]
		for i := range m {
			copy(t[i*m:][:m], h.v)
		}
		for _, s := range h.corrections {
			t[s.i*m+s.j] += s.z
		}
	}
	l.transforms = nil
}

// Use the same scratch, gathers, output order and child kernels as
// the sparse representation. No scalar is skipped within a dense T.
func (l *line) forward(mid, small, x []int64, cols []int, b, step int) {
	m := b / 2
	for q := range b {
		t := l.full[q*m*m:][:m*m]
		v := small[:m]
		for j := range m {
			v[j] = x[cols[j*b+q]*step]
		}
		for i := range m {
			r := t[i*m:][:m]
			s := r[0] * v[0]
			for j := 1; j < m; j++ {
				s += r[j] * v[j]
			}
			mid[i*b+q] = s
		}
	}
}

func (l *line) backward(y, small, mid []int64, cols []int, b, step int) {
	m := b / 2
	for q := range b {
		t := l.full[q*m*m:][:m*m]
		v := small[:m]
		for j, a := range t[:m] {
			v[j] = a * mid[q]
		}
		for i := 1; i < m; i++ {
			z := mid[i*b+q]
			for j, a := range t[i*m:][:m] {
				v[j] += a * z
			}
		}
		for j, z := range v {
			y[cols[j*b+q]*step] += z
		}
	}
}
