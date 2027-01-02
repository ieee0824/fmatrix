//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

type leanStats struct {
	calls, adds, peak, live, external, left, right, bound, g, groups int
}

// Keep raw rows at the high end. The first 2*groups rows of that
// suffix expand in order into the first 5*groups destination rows.
// The other rows are already in their final positions.
func (p *leanPlan) runLean(dst, external []float32, j int, v leanMode) (s leanStats) {
	m, k, n, t := p.m, p.k, p.n, p.t
	data, tab, bound := p.choose(j, v.policy)
	s.g, s.bound = tab.rule.v.g, bound
	dst = dst[: m*n : m*n]
	off := (m - t) * n
	rem := t
	var fixed []float32
	if v.stay {
		fixed = dst[: k*n : k*n]
		data.read(fixed, 0)
		s.right = k * n
	}
	for _, band := range v.parts {
		rows := band.Rows
		rem -= rows
		start := off + rem*n
		raw := dst[start:][: rows*n : rows*n]
		panel := dst[:start:start]
		if v.external {
			panel = external
		}
		at := 0
		for step := range band.Calls {
			d := 1 + (k-at-1)/(band.Calls-step)
			var a, b []float32
			if v.stay {
				b = fixed
				a = panel[k*n:][: rows*d : rows*d]
			} else {
				a = panel[: rows*d : rows*d]
				b = panel[rows*d:][: d*n : d*n]
				data.read(b, at*(n/5))
				s.right += d * n
			}
			p.panel(a, tab, rem, rows, at, d)
			if at == 0 {
				single.SGEMM(raw, a, b, rows, d, n, d)
			} else {
				single.SGEMMAdd(raw, a, b, rows, d, n, d)
				s.adds++
			}
			words := (rows + n) * d
			if v.external {
				s.external = max(s.external, words)
				words = 0
			}
			s.live = max(s.live, (t-rem)*n+words)
			s.left += rows * d
			s.calls++
			s.peak = max(s.peak, d)
			at += d
		}
		if at != k {
			panic("left depth")
		}
	}
	if rem != 0 {
		panic("left height")
	}
	for i := range p.groups {
		out := dst[i*5*n:][:5*n]
		src := dst[off+i*2*n:][:2*n]
		if splitLadder2(&tab.rule, out, src, bound) {
			s.groups += p.fix(&data, i, out, tab.rule.good)
		}
	}
	return
}
