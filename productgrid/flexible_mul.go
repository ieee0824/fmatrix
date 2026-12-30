package productgrid

// Mul evaluates the compiled integer program. The layout, in-place
// and workspace requirements are identical to those of Matrix.Mul.
func (p *Flexible) Mul(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, false)
}

// MulTranspose reverses all layers and transposes every two-by-two map.
func (p *Flexible) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, true)
}

func (p *Flexible) product(y, x []int64, width int, work []int64, rev bool) error {
	if p == nil || len(p.rows) < 2 || width < 1 || len(x)/width != len(p.rows) || len(x)%width != 0 || len(y) != len(x) {
		return ErrShape
	}
	n := len(p.rows)
	if len(work) < n {
		return ErrWork
	}
	in, out := p.cols, p.rows
	if rev {
		in, out = out, in
	}
	v := work[:n]
	for j := range width {
		for i, q := range in {
			v[i] = q.scale * x[q.index*width+j]
		}
		if !rev {
			p.binaryProduct(v, false)
		} else {
			p.wideProduct(v)
		}
		for i, c := range p.mid {
			v[i] *= int64(c)
		}
		if !rev {
			p.wideProduct(v)
		} else {
			p.binaryProduct(v, true)
		}
		for i, q := range out {
			y[q.index*width+j] = q.scale * v[i]
		}
	}
	return nil
}

func (p *Flexible) binaryProduct(v []int64, rev bool) {
	for k := range p.dual {
		h := k
		if rev {
			h = len(p.dual) - 1 - k
		}
		step := 1 << h
		if p.streams != nil {
			packedProduct(v, p.streams[h], step, rev)
			continue
		}
		layer := p.dual[h]
		for base := 0; base < len(v); base += 2 * step {
			for i := base; i < base+step; i++ {
				j := i + step
				a, b := layer[i], layer[j]
				if rev {
					a.b, b.a = b.a, a.b
				}
				u, w := v[i], v[j]
				v[i], v[j] = u*int64(a.a)+w*int64(a.b), u*int64(b.a)+w*int64(b.b)
			}
		}
	}
}

// The wide factors are symmetric and commute with one another.
func (p *Flexible) wideProduct(v []int64) {
	step := 1 << len(p.dual)
	for _, t := range p.wide {
		block := len(t) * step
		for base := 0; base < len(v); base += block {
			for j := base; j < base+step; j++ {
				u := v[j]
				for r := j + step; r < base+block; r += step {
					u += v[r]
				}
				for r, c := range t {
					idx := j + r*step
					v[idx] = u + v[idx]*int64(c-1)
				}
			}
		}
		step = block
	}
}
