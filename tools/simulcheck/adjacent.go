package main

import "fmatrix/internal/benchpair"

type adjacentPlan struct {
	v             adjacentRule
	half, h       int
	masks         *overlapMasks
	left, scratch []float32
	right         [benchpair.Changes][]float32
	good          []int32
	ready         bool
}
type adjacentStats struct {
	alerts, bad, broken, endpoint, dots int
	fallback                            bool
}

func (r *rowData) adjacentPlan(masks *overlapMasks, power bool) *adjacentPlan {
	v := adjacentChoice(r.k, power)
	if !v.valid() {
		panic("invalid adjacent rule")
	}
	m, k, n := r.m, r.k, r.n
	if m < 2 || m%2 != 0 || n < 4 || n%4 != 0 {
		return &adjacentPlan{}
	}
	half, h := m/2, n/4
	for i := range half {
		if masks.weight[i] > v.xLimit() || masks.weight[i+half] >= v.d {
			return &adjacentPlan{}
		}
	}
	p := &adjacentPlan{v: v, half: half, h: h, masks: masks, ready: true,
		left: make([]float32, half*k), scratch: make([]float32, 3*h), good: make([]int32, h)}
	for i := range p.left {
		p.left[i] = float32(int(r.a[i]) + v.a*int(r.a[i+half*k]))
	}
	for j, src := range r.b {
		p.right[j] = make([]float32, 3*h*k)
		for l := range k {
			in := src[l*n:][:n]
			out := p.right[j][l*3*h:][:3*h]
			for i := range out {
				out[i] = scaledUnit * float32(int(in[i])+v.b*int(in[i+h]))
			}
		}
	}
	return p
}

func adjacentScalar(v adjacentRule, h, limit, col int, x, y, raw []float32) bool {
	var z [3]int
	for i := range z {
		value := raw[col+h*i]
		if !scaledFinite(value) {
			return false
		}
		z[i] = int(value * scaledBack)
	}
	u, t := v.decode(z)
	for i := range u {
		x[col+i*h], y[col+i*h] = float32(u[i]), float32(t[i])
	}
	return oddAbs(t[0]) <= limit
}

// A bad observation breaks the chain. Recompute one adjacent pair
// of row results per connected component and propagate along its
// finite edges. With no breaks, x[0] is already certified modulo a.
func (p *adjacentPlan) repair(j, row int, x, y, raw []float32, full bool, s *adjacentStats) {
	v, h := p.v, p.h
	for col, ok := range p.good {
		if ok != 0 {
			continue
		}
		s.alerts++
		gaps := 0
		var z [3]int
		for i := range z {
			e := raw[col+i*h]
			if !scaledFinite(e) {
				gaps |= 1 << i
				s.bad++
				continue
			}
			z[i] = int(e * scaledBack)
		}
		if gaps != 0 {
			s.broken++
		} else {
			s.endpoint++
		}
		last := 0
		for i := range 4 {
			c := col + i*h
			switch {
			case i == 0 && gaps == 0 && !full:
				y[c] = float32(p.masks.direct(j, row+p.half, c))
				s.dots++
			case i == 0 || full || gaps&(1<<(i-1)) != 0:
				x[c], y[c] = float32(p.masks.direct(j, row, c)), float32(p.masks.direct(j, row+p.half, c))
				s.dots += 2
			default:
				next := (z[i-1] - last) / v.b
				r := centeredOdd(next, v.a)
				x[c], y[c] = float32(r), float32((next-r)/v.a)
			}
			last = int(x[c]) + v.a*int(y[c])
		}
	}
}
