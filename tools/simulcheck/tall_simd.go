//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

// Complete consecutive bands from the bottom. The high end of dst
// contains raw packed outputs. Never borrow words occupied by a prior
// band or by the partial result of the current one.
func (p *wavesPlan) runTall(dst, external []float32, j int, ord tallOrder) (s tallStats) {
	m, k, n, l := p.m, p.k, p.n, p.l
	dst = dst[: m*n : m*n]
	if ord.retain {
		external = external[: k*l : k*l]
		p.rightPanel(external, j)
		s.right, s.external = k*l, k*l
	}
	rem := m
	for _, band := range ord.parts {
		rows := band.Rows
		rem -= rows
		start := m*(n-l) + rem*l
		raw, work := dst[start:][:rows*l:rows*l], dst[:start:start]
		at := 0
		for step := range band.Calls {
			d := ord.unit * (1 + ((k-at)/ord.unit-1)/(band.Calls-step))
			a := work[: rows*d : rows*d]
			var b []float32
			here := rows*d + (m-rem)*l
			if ord.retain {
				b = external[at*l:][: d*l : d*l]
				p.tallPanels(a, nil, j, rem, rows, at, d)
			} else {
				b = work[rows*d:][: d*l : d*l]
				p.tallPanels(a, b, j, rem, rows, at, d)
				here += d * l
				s.right += d * l
			}
			s.left += rows * d
			s.peakWords = max(s.peakWords, here)
			if at == 0 {
				single.SGEMM(raw, a, b, rows, d, l, d)
			} else {
				single.SGEMMAdd(raw, a, b, rows, d, l, d)
				s.adds++
			}
			s.peak = max(s.peak, d)
			s.calls++
			at += d
		}
		if at != k {
			panic("strip depth")
		}
		s.bands++
	}
	if rem != 0 {
		panic("strip height")
	}
	end := m * (n - l)
	for row := range m {
		bound := waveWeight(p.left, row*k, k)
		buf := dst[end+row*l:][:l]
		out := dst[row*n:][:n]
		if splitLadder2(p.rule, out, buf, bound) {
			p.fix(j, row, out, &s.roomStats)
		}
	}
	return
}
