package factorgrid

// Mul computes y=A*x. Inputs and outputs are row-major with width
// right-hand sides. Products and sums have int64 wraparound semantics.
// The workspace must be disjoint from both operands. In-place use is
// supported for square matrices when x and y coincide exactly.
func (p *Matrix) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}

// MulTranspose computes y=A^T*x under the same contract as Mul.
func (p *Matrix) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}

func (p *Matrix) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.work == 0 || width < 1 {
		return ErrShape
	}
	in, out := p.cols, p.rows
	if tr {
		in, out = out, in
	}
	if len(x)/width != len(in) || len(y)/width != len(out) || len(x)%width != 0 || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	size := max(p.h, p.w)
	v, tmp := work[:size], work[size:p.work]
	for j := range width {
		for i := len(in) - 1; i >= 0; i-- {
			s := in[i]
			z := s.scale * x[i*width+j]
			if s.word < 0 {
				v[^s.word] += z
			} else {
				v[s.word] = z
			}
		}
		for i := range p.stages {
			if tr {
				i = len(p.stages) - 1 - i
			}
			p.stages[i].run(v, tmp, tr)
		}
		for i, s := range out {
			y[i*width+j] = s.scale * v[s.index()]
		}
	}
	return nil
}

func (s stage) run(v, tmp []int64, tr bool) {
	r, c, step := s.Rows, s.Cols, s.suffix
	row, col := c, 1
	if tr {
		r, c = c, r
		row, col = 1, r
	}
	if r == 2 && c == 2 {
		for x := range s.prefix {
			for u := range step {
				i := x*2*step + u
				pos := s.index(x*step+u) * 4
				t := s.coeff[pos : pos+4]
				a, b := v[i], v[i+step]
				v[i], v[i+step] = a*t[0]+b*t[col], a*t[row]+b*t[3]
			}
		}
		return
	}

	// Different suffixes have different residues modulo step.
	// Contract forward or expand backward so the next unprocessed
	// prefix never overlaps the current output.
	for x := range s.prefix {
		if r > c {
			x = s.prefix - 1 - x
		}
		for u := range step {
			src, dst := x*c*step+u, x*r*step+u
			pos := s.index(x*step+u) * r * c
			t := s.coeff[pos : pos+r*c]
			if r <= c {
				for i := range r {
					a := v[src] * t[i*row]
					for j := 1; j < c; j++ {
						a += v[src+j*step] * t[i*row+j*col]
					}
					tmp[i] = a
				}
				for i := range r {
					v[dst+i*step] = tmp[i]
				}
			} else {
				for j := range c {
					tmp[j] = v[src+j*step]
				}
				for i := range r {
					a := tmp[0] * t[i*row]
					for j := 1; j < c; j++ {
						a += tmp[j] * t[i*row+j*col]
					}
					v[dst+i*step] = a
				}
			}
		}
	}
}
