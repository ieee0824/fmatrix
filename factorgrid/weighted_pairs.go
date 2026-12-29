package factorgrid

// Non-geometric profiles and higher bases use one pair of coefficients
// per weight. Keep all scalar products in this control, even for 0 or 1.
// The Q=2 power plans have specialized kernels without these tables.
func profilePairs(l *layer, w []int64, method JohnsonMethod) (*Johnson, error) {
	if !method.folded() || l.k != 2*l.r || method == PrunedPairs && l.r < 3 || method == SplitPairs && l.r < 2 {
		return nil, ErrLayerMethod
	}
	diag, repair, err := pairCoefficients(w, method)
	if err != nil {
		return nil, err
	}
	p := complementPlan(l, method)
	p.diag, p.repair = diag, repair
	return p, nil
}

func (p *Johnson) weightedStats(input int) Stats {
	n, h := p.n/2, p.f.size
	c := h - n
	if p.r >= 3 {
		c = p.f.offset[p.r-3] - n
	}
	s := Stats{CoreRows: p.n, CoreCols: p.n, Coefficients: len(p.diag), IndexBytes: p.indexBytes(),
		Additions: input - p.n + 2*(2*p.r+1)*(h-n), Multiplies: len(p.rows) + len(p.cols)}
	if p.method == ComplementPairs {
		s.Additions += 2*h - c
		s.Multiplies += 4*h - 3*c
		return s
	}
	s.Additions -= 2*n - 2 + c
	if p.method == PrunedPairs {
		s.Additions += 2*n + 2*(h-c)
		s.Multiplies += 4*h - 3*c
	} else {
		s.Additions += 4 * n
		s.Multiplies += 2*h - c
		if p.repair {
			s.Additions += n
			s.Multiplies += n
		}
	}
	return s
}

func (p *Johnson) weightedPairs(work []int64) {
	f := p.f
	x, y := work[:f.size], work[f.size:]
	n, q := p.n/2, p.r-1
	var buf [17]int
	var ends []int
	if p.method != ComplementPairs {
		ends = buf[:p.r+1]
		if q == 1 {
			ends = ends[:1]
		}
		f.boundaries(ends)
	}
	switch p.method {
	case ComplementPairs:
		f.down(x)
		f.down(y)
	case PrunedPairs:
		// S=Y-X, R=X is invertible over the integers.
		for i, a := range x[:n] {
			x[i], y[i] = y[i]-a, a
		}
		f.down(x)
		f.lowDown(y, ends)
	case SplitPairs:
		if p.repair {
			if q == 1 {
				p.weightedSix(x, y)
				return
			}
			f.splitDown(x, y, ends, n)
		} else {
			for i, a := range x[:n] {
				x[i], y[i] = y[i]-a, y[i]+a
			}
			f.down(x)
		}
		f.lowDown(y, ends)
	}
	end := f.size
	for j, start := range f.offset {
		u, v := x[start:end], y[start:end]
		a, b := p.diag[2*j], p.diag[2*j+1]
		if j == q-1 {
			if p.method == ComplementPairs {
				for i, z := range u {
					w := a * (z + v[i])
					u[i], v[i] = w, w
				}
			} else {
				for i := range u {
					u[i] *= a
				}
			}
		} else {
			switch p.method {
			case ComplementPairs:
				for i, z := range u {
					w := v[i]
					u[i], v[i] = a*z+b*w, b*z+a*w
				}
			case PrunedPairs:
				twice := 2 * b
				for i, z := range u {
					w := v[i]
					u[i], v[i] = a*z+b*w, b*z+twice*w
				}
			case SplitPairs:
				for i := range u {
					u[i] *= a
				}
				// A correction needs the original R until its group is reversed.
				if j != q || !p.repair {
					for i := range v {
						v[i] *= b
					}
				}
			}
		}
		end = start
	}
	f.up(x)
	if p.method == ComplementPairs {
		f.up(y)
		return
	}
	for i := len(ends) - 1; i >= 0; i-- {
		lo, hi := 0, ends[i]
		if i > 0 {
			lo = ends[i-1]
		}
		if p.repair {
			start, count := f.block(lo, hi)
			u, v := x[start:start+count], y[start:start+count]
			a, b := p.diag[2*q], p.diag[2*q+1]
			fix := x[n : n+count]
			for i, z := range v {
				fix[i], v[i] = a*z, b*z
			}
			f.lowReverse(y, lo, hi)
			for i, z := range u {
				u[i], v[i] = v[i]-z+fix[i], v[i]+z
			}
		} else {
			f.lowReverse(y, lo, hi)
		}
	}
	if p.repair {
		return
	}
	if p.method == PrunedPairs {
		for i, z := range x[:n] {
			x[i], y[i] = y[i]-z, z
		}
	} else {
		for i, z := range x[:n] {
			x[i], y[i] = y[i]-z, y[i]+z
		}
	}
}

func (p *Johnson) weightedSix(x, y []int64) {
	s := y[0] - x[0]
	for i := 1; i < 3; i++ {
		s += y[i] - x[i]
	}
	low := p.diag[0] * s
	a, b := p.diag[2], p.diag[3]
	for i, z := range x[:3] {
		r := z + y[i]
		u, v := a*z+low, b*r
		x[i], y[i] = v-u+a*r, v+u
	}
}
