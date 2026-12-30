package productgrid

// Mul writes A*x. Inputs and outputs are n by width, row-major.
// The workspace must be disjoint from both. Exact in-place use y=x
// is allowed. Other partial overlaps of x and y are unsupported.
func (p *Matrix) Mul(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, false)
}

// MulTranspose writes A^T*x under the same contract as Mul.
func (p *Matrix) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.product(y, x, width, work, true)
}

func (p *Matrix) product(y, x []int64, width int, work []int64, reverse bool) error {
	if p == nil || len(p.rows) < 2 || width < 1 || len(x)/width != len(p.rows) || len(x)%width != 0 || len(y) != len(x) {
		return ErrShape
	}
	n := len(p.rows)
	if len(work) < n {
		return ErrWork
	}
	in, out := p.cols, p.rows
	if reverse {
		in, out = out, in
	}
	buf := work[:n]
	for j := range width {
		for i, q := range in {
			buf[i] = q.scale * x[q.index*width+j]
		}
		step := 1
		for _, f := range p.axes {
			applyAxis(buf, step, f, p.pairs)
			step *= f.Width
		}
		for i, q := range out {
			y[q.index*width+j] = q.scale * buf[i]
		}
	}
	return nil
}

func applyAxis(buf []int64, step int, f Axis, pairs bool) {
	n := len(buf)
	block := step * f.Width
	if pairs && f.Width == 2 {
		w := f.Delta + 1
		for base := 0; base < n; base += block {
			a, b := buf[base:base+step], buf[base+step:base+block]
			for i, u := range a {
				v := b[i]
				a[i], b[i] = w*u+v, u+w*v
			}
		}
		return
	}
	for start := 0; start < n; start += block {
		line := buf[start:][:block]
		for b := range step {
			v := line[b]
			for i := b + step; i < block; i += step {
				v += line[i]
			}
			if f.Delta == 1 {
				for i := b; i < block; i += step {
					line[i] += v
				}
			} else {
				for i := b; i < block; i += step {
					line[i] = v + f.Delta*line[i]
				}
			}
		}
	}
}
