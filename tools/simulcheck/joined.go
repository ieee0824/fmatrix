package main

type joinedPlan struct {
	*couplePlan
	layout   joinLayout
	width    int
	separate bool
}

func (r *rowData) joinedPlan(short, separate bool) *joinedPlan {
	if r.m < 2 || r.m%2 != 0 || r.n < 6 || r.n%3 != 0 {
		panic("joined shape")
	}
	h, k, rows := r.n/3, r.k, r.m/2
	v, d := joinChoice(k, short)
	span := v.checkWidth(h)
	width := 2*h + span
	if separate {
		width = 2 * h
	}
	p := &couplePlan{v: v, rows: rows, k: k, h: h, span: span, pairs: make([]float32, rows*k), bound: make([]int, r.m),
		scratch: make([]float32, width), good: make([]int32, h)}
	if separate {
		p.check = make([]float32, span*rows)
	}
	for i, x := range r.a {
		if x != 0 {
			p.bound[i/k]++
		}
	}
	for _, b := range p.bound {
		p.peak = max(p.peak, b)
	}
	for i := range p.pairs {
		p.pairs[i] = float32(int(r.a[i]) + v.a*int(r.a[rows*k+i]))
	}
	for j, b := range r.b {
		p.codes[j], p.packed[j], p.aux[j] = d.pack(v, k, h, b, separate)
	}
	return &joinedPlan{p, d, width, separate}
}

func (p *joinedPlan) fixChecks(j, row int, x, y, src, check []float32, s *coupleStats) {
	for offset, raw := range check {
		pred := p.layout.predict(p.v.a, p.h, p.span, offset, x, y)
		if scaledFinite(raw) && int64(raw*scaledBack) == pred {
			continue
		}
		s.groups++
		if !scaledFinite(raw) {
			s.checkBad++
		}
		for i := offset; i < p.h; i += p.span {
			if p.good[i] != 0 {
				p.repair(j, row, i, x, y, src, false, s)
				s.linked++
			}
		}
	}
}
