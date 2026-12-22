package residual

// Products counts the scalar multiplications on a hybrid right operand.
func (p *Baseline) Products(h *Hybrid) int64 {
	if p.k != h.k {
		panic(ErrShape)
	}
	var total int64
	for _, e := range p.entries {
		r := h.rows[e.j]
		total += int64(r.end - (r.start &^ contiguous))
	}
	return total
}

// ProductGrid certifies all intermediate sums in Mul and MulHybrid
// when h contains the right operand. A persistent update is used at
// most once per output. The corrections never feed back into the state.
func (p *Baseline) ProductGrid(h *Hybrid) Grid {
	if p.k != h.k {
		panic(ErrShape)
	}
	mass := make([]Grid, p.k)
	for _, e := range p.entries {
		mass[e.j].term(e.x)
	}
	return h.grid(mass)
}

// Mul computes A B with a new k by n dense right operand. Provide
// m*n output floats and at least n scratch floats, all disjoint.
func (p *Baseline) Mul(c, b, work []float32, n int) {
	if !size(p.k, n) || len(b) != p.k*n {
		panic(ErrShape)
	}
	p.apply(c, b, work, nil, n, true)
}

// MulHybrid applies the same baseline to an encoded right operand.
// c has m*n elements and must not overlap the n-float work row.
func (p *Baseline) MulHybrid(c []float32, h *Hybrid, work []float32) {
	if h.k != p.k {
		panic(ErrShape)
	}
	p.apply(c, nil, work, h, h.n, false)
}

func (p *Baseline) apply(c, b, work []float32, h *Hybrid, n int, small bool) {
	if !size(p.m, n) || len(c) != p.m*n || len(work) < n {
		panic(ErrShape)
	}
	if small && n <= 4 {
		if n == 1 {
			p.scalar(c, b)
		} else {
			p.narrow(c, b, n)
		}
		return
	}
	y := work[:n]
	clear(y)
	for i := range p.m {
		for _, e := range p.entries[p.offset[i]:p.split[i]] {
			if h == nil {
				j := int(e.j) * n
				update(y, y, b[j:j+n], e.x)
			} else {
				h.apply(y, y, e)
			}
		}
		d := c[i*n : (i+1)*n]
		begin, end := p.split[i], p.offset[i+1]
		if begin == end {
			copy(d, y)
			continue
		}
		base := y
		for _, e := range p.entries[begin:end] {
			if h == nil {
				j := int(e.j) * n
				update(d, base, b[j:j+n], e.x)
			} else {
				h.apply(d, base, e)
			}
			base = d
		}
	}
}

func (h *Hybrid) apply(d, base []float32, e entry) {
	r := h.rows[e.j]
	if r.start&contiguous != 0 {
		update(d, base, h.dense[r.start&^contiguous:r.end], e.x)
		return
	}
	if &d[0] != &base[0] {
		copy(d, base)
	}
	for _, q := range h.sparse[r.start:r.end] {
		d[q.j] += float32(e.x * q.x)
	}
}
