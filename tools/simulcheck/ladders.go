package main

import "fmatrix/internal/benchpair"

type ladderPlan struct {
	v                ladderRule
	rows, k, h, peak int
	bound            []int
	packed           [benchpair.Changes][]float32
	codes            [benchpair.Changes]ladderCodes
	scratch          []float32
	good             []int32
}

func (r *rowData) laddersPlan(m int, loose bool) *ladderPlan {
	v := ladderChoice(r.k, m, loose)
	if r.n <= 0 || r.n%(2*m+1) != 0 || r.m < 1 {
		panic("ladder shape")
	}
	h := r.n / (2*m + 1)
	p := &ladderPlan{v: v, rows: r.m, k: r.k, h: h, bound: make([]int, r.m), scratch: make([]float32, m*h), good: make([]int32, h)}
	for row := range p.bound {
		if loose {
			p.bound[row] = r.k
		} else {
			for _, a := range r.a[row*r.k:][:r.k] {
				if a != 0 {
					p.bound[row]++
				}
			}
		}
		p.peak = max(p.peak, p.bound[row])
	}
	if p.peak >= v.q {
		return p
	}
	for j, b := range r.b {
		p.codes[j], p.packed[j] = v.pack(b, r.k, h)
	}
	return p
}

type ladderStats struct {
	rows, groups, bad, broken, dots int
	fallback                        bool
}

func (v ladderRule) read(src []float32, h, col int) (z [3]int, missing int) {
	for i := range v.m {
		a := src[i*h+col]
		if !scaledFinite(a) {
			missing |= 1 << i
		} else {
			z[i] = int(a * scaledBack)
		}
	}
	return
}

// Scalar tails have the same contract as vector lanes. In a rejected
// group everything will be replaced by the slower recovery pass.
func (p *ladderPlan) tail(dst, src []float32, bound, col int) bool {
	h, v := p.h, p.v
	z, miss := v.read(src, h, col)
	if miss != 0 {
		return false
	}
	ok := true
	x := v.recover(z, 0, bound, func(int) int { ok = false; return 0 })
	if ok {
		for j, y := range x[:2*v.m+1] {
			dst[j*h+col] = float32(y)
		}
	}
	return ok
}

func (p *ladderPlan) repair(j int, a, dst, src []float32, bound int, full bool, s *ladderStats) {
	h, v := p.h, p.v
	s.rows++
	for col, ok := range p.good {
		if ok != 0 {
			continue
		}
		s.groups++
		z, miss := v.read(src, h, col)
		if miss != 0 {
			s.broken++
		}
		for i := range v.m {
			if miss&(1<<i) != 0 {
				s.bad++
			}
		}
		direct := func(pos int) int {
			value := 0
			for l, x := range a {
				value += int(x) * int(ladderTrits[p.codes[j].index(l*h+col)][pos])
			}
			s.dots++
			return value
		}
		if full {
			var x [7]int
			for l, y := range a {
				row := &ladderTrits[p.codes[j].index(l*h+col)]
				for i := range 2*v.m + 1 {
					x[i] += int(y) * int(row[i])
				}
			}
			for i, y := range x[:2*v.m+1] {
				dst[i*h+col] = float32(y)
			}
			s.dots += 2*v.m + 1
			continue
		}
		x := v.recover(z, miss, bound, direct)
		for i, y := range x[:2*v.m+1] {
			dst[i*h+col] = float32(y)
		}
	}
}
