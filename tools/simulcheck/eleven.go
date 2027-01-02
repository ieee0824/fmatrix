package main

type elevenPlan struct {
	masks           *overlapMasks
	k, h            int
	packed, scratch []float32
	good            []int32
}

func (r *rowData) elevenPlan(j int, m *overlapMasks) *elevenPlan {
	if r.n < 11 || r.n%11 != 0 || r.k < 1 || r.k > 1152 {
		panic("eleven shape")
	}
	h := r.n / 11
	p := &elevenPlan{m, r.k, h, make([]float32, r.k*4*h), make([]float32, 4*h), make([]int32, h)}
	p.prepare(r.b[j])
	return p
}

func (p *elevenPlan) prepare(b []int8) {
	h := p.h
	for l := range p.k {
		x := b[11*h*l:][:11*h]
		z := p.packed[4*h*l:][:4*h]
		for i := range h {
			for j := range 3 {
				z[j*h+i] = scaledUnit * float32(int(x[j*h+i])+elevenLo*(int(x[(4+j)*h+i])+elevenMid*int(x[(7+j)*h+i])))
			}
			z[3*h+i] = scaledUnit * float32(int(x[3*h+i])+elevenLo*(int(x[7*h+i])+5*int(x[8*h+i])+25*int(x[9*h+i])+128*int(x[10*h+i])))
		}
	}
}

func (p *elevenPlan) tail(dst, src []float32, i, n int) bool {
	var z [4]int
	for j := range z {
		v := src[j*p.h+i]
		if !scaledFinite(v) {
			return false
		}
		z[j] = int(v * scaledBack)
	}
	x, ok := elevenRead(z, n)
	if ok {
		for j, v := range x {
			dst[j*p.h+i] = float32(v)
		}
	}
	return ok
}

func (p *elevenPlan) repair(j, row int, out, in []float32, s *sidonStats) {
	for i, ok := range p.good {
		if ok != 0 {
			continue
		}
		s.alerts++
		for d := range 4 {
			if !scaledFinite(in[d*p.h+i]) {
				s.badMain++
			}
		}
		for d := range 11 {
			out[d*p.h+i] = float32(p.masks.direct(j, row, d*p.h+i))
		}
		s.dots += 11
	}
}
