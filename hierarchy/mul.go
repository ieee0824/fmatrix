package hierarchy

// Mul writes A*x, with x and y of shape Order by width, in row-major
// order. Disjoint storage for inputs, outputs and workspace is required.
// The same workspace serves every right-hand column.
func (p *Matrix) Mul(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, 0)
}

// MulTranspose has the same layout and workspace contract, using A^T.
func (p *Matrix) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, 1)
}
func (p *Matrix) product(y, x []int64, width int, work []int64, rev int) error {
	if p == nil || p.n <= 0 || width <= 0 || len(x)/width != p.n || len(x)%width != 0 || len(y) != len(x) {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	for q := range width {
		p.column(y[q:], x[q:], width, work, rev)
	}
	return nil
}

// Evaluate forward lines first. Their output maps cover each index
// exactly once, so neither direct nor transposed calls need a clear.
func (p *Matrix) column(y, x []int64, step int, work []int64, rev int) {
	z := p.split
	if z == nil {
		n := p.n
		if rev == 0 {
			for i := range n {
				r := p.dense[i*n:][:n]
				s := r[0] * x[0]
				for j := 1; j < n; j++ {
					s += r[j] * x[j*step]
				}
				y[i*step] = s
			}
		} else {
			for j, v := range p.dense[:n] {
				y[j*step] = v * x[0]
			}
			for i := 1; i < n; i++ {
				s := x[i*step]
				for j, v := range p.dense[i*n:][:n] {
					y[j*step] += v * s
				}
			}
		}
		return
	}

	b, half := z.b, p.n/2
	mid, small, scratch := work[:half], work[half:][:b], work[half+b:]
	for g := range 2 {
		rows, cols := z.maps(rev, g)
		f := &z.lines[rev][g]
		if f.full != nil {
			f.forward(mid, small, x, cols, b, step)
		}
		for q, h := range f.transforms {
			// Gather one transfer column. Its sparse update reads the
			// gathered entries rather than gathering each correction.
			for j := range h.v {
				small[j] = x[cols[j*b+q]*step]
			}
			if h.reuse != nil {
				h.reuse.forward(mid, small, b, q)
				continue
			}
			var sum int64
			if u := h.unit; u >= 0 {
				sum = small[u]
				for j := range u {
					sum += h.v[j] * small[j]
				}
				for j := u + 1; j < len(h.v); j++ {
					sum += h.v[j] * small[j]
				}
			} else {
				sum = h.v[0] * small[0]
				for j := 1; j < len(h.v); j++ {
					sum += h.v[j] * small[j]
				}
			}
			for i := range h.v {
				mid[i*b+q] = sum
			}
			for _, s := range h.corrections {
				mid[s.i*b+q] += s.z * small[s.j]
			}
		}
		for i := range f.children {
			f.children[i].column(small, mid[i*b:][:b], 1, scratch, 0)
			for j, t := range rows[i*b:][:b] {
				y[t*step] = small[j]
			}
		}
	}
	for g := range 2 {
		rows, cols := z.maps(1-rev, g)
		r := &z.lines[1-rev][g]
		for i := range r.children {
			for j, t := range rows[i*b:][:b] {
				small[j] = x[t*step]
			}
			r.children[i].column(mid[i*b:][:b], small, 1, scratch, 1)
		}
		if r.full != nil {
			r.backward(y, small, mid, cols, b, step)
		}
		for q, h := range r.transforms {
			sum := mid[q]
			for i := 1; i < len(h.v); i++ {
				sum += mid[i*b+q]
			}
			if h.reuse != nil {
				h.reuse.backward(small, mid, b, q, sum)
			} else {
				for j, v := range h.v {
					if j == h.unit {
						small[j] = sum
					} else {
						small[j] = v * sum
					}
				}
				for _, s := range h.corrections {
					small[s.j] += s.z * mid[s.i*b+q]
				}
			}
			for j := range h.v {
				y[cols[j*b+q]*step] += small[j]
			}
		}
	}
}
