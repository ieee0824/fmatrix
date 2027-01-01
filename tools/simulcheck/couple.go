package main

import "fmatrix/internal/benchpair"

type couplePlan struct {
	v                coupleRule
	rows, k, h, span int
	pairs            []float32
	bound            []int
	peak             int
	codes            [benchpair.Changes][]byte
	packed, aux      [benchpair.Changes][]float32
	scratch, check   []float32
	good             []int32
}
type coupleStats struct {
	local, miss, groups, checkBad, linked, paired, low, dots int
	fallback                                                 bool
}

func (r *rowData) couplePlan(extra bool) *couplePlan {
	if r.m < 2 || r.m%2 != 0 || r.n < 3 || r.n%3 != 0 {
		panic("coupled shape")
	}
	h, k, rows := r.n/3, r.k, r.m/2
	v := coupleChoice(k, extra)
	span := v.checkWidth(h)
	p := &couplePlan{v: v, rows: rows, k: k, h: h, span: span, pairs: make([]float32, rows*k), bound: make([]int, r.m),
		scratch: make([]float32, 2*h), check: make([]float32, span*rows), good: make([]int32, h)}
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
		p.codes[j], p.packed[j], p.aux[j] = v.pack(k, h, b)
	}
	return p
}

func (p *couplePlan) tail(x, y, src []float32, wx, wy, col int, square bool) bool {
	u, v := src[col], src[p.h+col]
	if !scaledFinite(u) || !scaledFinite(v) {
		return false
	}
	z := p.v.guess(int(u*scaledBack), int(v*scaledBack))
	if !p.v.certify(z, wx, wy, square) {
		return false
	}
	for i := range 3 {
		x[i*p.h+col] = float32(z[i])
		y[i*p.h+col] = float32(z[i+3])
	}
	return true
}

// Reuse a finite neighbour on either side of one direct dot with
// the paired left row. Split the resulting Ti; a single low dot
// suffices when its centre is not certified by the left support.
func (p *couplePlan) repair(j, row, col int, x, y, src []float32, whole bool, s *coupleStats) {
	h, v := p.h, p.v
	left := p.pairs[row*p.k:][:p.k]
	code := p.codes[j]
	a, b := int32(v.a), int32(v.b)
	if whole {
		var t [6]int32
		for i, z := range left {
			low := int32(z)
			high := (low+a+a/2)/a - 1
			low -= a * high
			for r, u := range coupleTrits[code[i*h+col]] {
				t[r] += low * u
				t[r+3] += high * u
			}
		}
		for i := range 3 {
			x[i*h+col] = float32(t[i])
			y[i*h+col] = float32(t[i+3])
		}
		s.dots += 6
		return
	}
	direct := func(k int, low bool) int32 {
		var result int32
		for i, z := range left {
			leftValue := int32(z)
			if low {
				leftValue -= a * ((leftValue+a+a/2)/a - 1)
			}
			result += leftValue * coupleTrits[code[i*h+col]][k]
		}
		if low {
			s.low++
		} else {
			s.paired++
		}
		s.dots++
		return result
	}
	var t [3]int32
	t[1] = direct(1, false)
	if scaledFinite(src[col]) {
		t[0] = int32(src[col]*scaledBack) - b*t[1]
	} else {
		t[0] = direct(0, false)
	}
	if scaledFinite(src[h+col]) {
		t[2] = (int32(src[h+col]*scaledBack) - t[1]) / b
	} else {
		t[2] = direct(2, false)
	}
	for k, z := range t {
		raw := int32(centeredOdd(int(z), v.a))
		if oddAbs(int(raw))+p.bound[row] >= v.a {
			raw = direct(k, true)
		}
		x[k*h+col], y[k*h+col] = float32(raw), float32((z-raw)/a)
	}
}

// A wrong shared check only affects the columns using that check.
// Repaired digits were already made exact and can stay in place.
func (p *couplePlan) repairChecks(j, row int, x, y, src, check []float32, whole bool, s *coupleStats) {
	for offset, raw := range check {
		var pred int64
		for i := offset; i < p.h; i += p.span {
			pred = pred*int64(p.v.m) + int64(y[i])
		}
		if scaledFinite(raw) && int64(raw*scaledBack) == pred {
			continue
		}
		s.groups++
		if !scaledFinite(raw) {
			s.checkBad++
		}
		for i := offset; i < p.h; i += p.span {
			if p.good[i] != 0 {
				p.repair(j, row, i, x, y, src, whole, s)
				s.linked++
			}
		}
	}
}
