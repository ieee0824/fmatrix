package factorgrid

// U transfers reach C nonzero parents and Z cancelled parents.
// Exactly U-C-Z of the recipients perform a binary operation.
// Keep the linear proxy in fifths so minimization never uses a float.
func (q trainCell) prices(width int, opt MergeTrainOptions) (lo, hi int64) {
	a, b, c := q.left, q.right, q.result
	u := a + b
	base := 2*u - c + int64(opt.Static)*q.static
	if opt.Mode == TrainExact {
		return base - q.cancel, base - q.cancel
	}
	zmin := max(0, a-c, b-c)
	zmax := min(a, b, (u-c)/2, int64(width)*q.static-c)
	if opt.Mode == TrainRuns {
		zmin = max(zmin, q.cancel)
		zmax = min(zmax, q.cancel+q.unseen)
	}
	lo, hi = base-zmax, base-zmin
	if opt.Mode == TrainLinear {
		return 5 * lo, 9*u - 3*c + 5*int64(opt.Static)*q.static
	}
	return
}

// Scan children before parents. Preserve the rectangle differences
// when reading a right boundary. A subsequent pass can reuse them
// after clearing the array and resetting the current site per row.
func (z *trainSweep) scan(mode MergeTrainMode, visit func(l, t, r int, q trainCell)) {
	d := z.d
	z.exact = mode == TrainExact
	z.runs = mode == TrainRuns
	z.bits = nil
	if z.exact && !z.outlier && z.packed != nil {
		z.bits = z.packed
		z.bits.reset(d)
	}
	if z.delta == nil {
		z.delta = make([]trainCell, d*(d+1))
	} else {
		clear(z.delta)
	}
	for j, s := range z.sites {
		if s.lo == 0 {
			z.current[s.row] = j
		}
	}
	acc := make([]trainCell, d+1)
	for r := 1; r <= d; r++ {
		z.advance(r)
		if z.bits != nil {
			z.bits.read(r)
		}
		clear(acc)
		for l := r - 1; l >= 0; l-- {
			row := z.delta[l*(d+1):]
			var q trainCell
			for t := 1; t < r; t++ {
				acc[t].add(row[t])
				q.add(acc[t])
				if t <= l {
					continue
				}
				item := q
				if item.cancel&1 != 0 {
					panic("train: partial cancellation")
				}
				item.cancel /= 2
				if z.bits != nil {
					item.cancel += z.bits.cancel(l, t)
				}
				visit(l, t, r, item)
			}
		}
	}
}

// Retain the upper witness for TrainBounds and the lower one for
// TrainRuns. In ties favor an even split, then the smaller t.
func (z *trainSweep) solve(opt MergeTrainOptions, visit func(l, t, r int, q trainCell)) ([]int, uint64, uint64) {
	d := z.d
	split := make([]int, d*d)
	lower := make([]int64, d*d)
	upper := make([]int64, d*d)
	z.scan(opt.Mode, func(l, t, r int, item trainCell) {
		pos := l*d + r - 1
		best := split[pos]
		if visit != nil {
			visit(l, t, r, item)
		}
		lo, hi := item.prices(z.width, opt)
		if z.runs {
			hi = lo
		}
		i, j := l*d+t-1, t*d+r-1
		lo += lower[i] + lower[j]
		hi += upper[i] + upper[j]
		if best == 0 || lo < lower[pos] {
			lower[pos] = lo
		}
		if best == 0 || hi < upper[pos] || hi == upper[pos] && min(t-l, r-t) > min(best-l, r-best) {
			best = t
			upper[pos] = hi
		}
		split[pos] = best
	})
	lb, ub := lower[d-1], upper[d-1]
	if opt.Mode == TrainLinear {
		lb, ub = max((lb+4)/5, (ub+5)/6), ub/5
	} else if z.runs {
		ub = 6 * lb / 5
	} else if opt.Mode == TrainBounds {
		lb = max(lb, (5*ub+5)/6)
	}
	return split, uint64(lb), uint64(ub)
}

// Recount the selected circuit in topological order. Only leaves
// with an outgoing edge are needed. In particular, p independent
// examples do not require a pass over p*m output cells, p*d inputs,
// or all the leaves used exclusively by singleton outputs.
func (p *MergeFlow) trainPrice(x []int64, width int, s *MergeTrainStats) {
	type source struct{ k, at int }
	var used []source
	for j := range p.d {
		for i := p.col[j]; i < p.col[j+1]; i++ {
			if p.routes[i].end < p.routes[i+1].end {
				used = append(used, source{int(i), j * width})
			}
		}
	}
	start := len(p.coef) + 1
	v := make([]int64, len(p.routes))
	for lane := range width {
		for _, q := range used {
			v[q.k+1] = p.coef[q.k] * x[q.at+lane]
		}
		for j, g := range p.pairs {
			a, b := v[g.a], v[flowAbs(g.b)]
			if g.b < 0 {
				b = -b
			}
			v[start+j] = a + b
			if a != 0 {
				s.Edges++
			}
			if b != 0 {
				s.Edges++
			}
			if a != 0 && b != 0 {
				s.Adds++
				if a+b == 0 {
					s.Cancelled++
				}
			}
		}
	}
	s.Pairs = len(p.pairs)
}
