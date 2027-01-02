//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func (p *wavesPlan) runTurn(dst []float32, j int, v turnOrder) (s tallStats) {
	m, k, n, w := p.m, p.k, p.n, p.l
	end := m * (n - w)
	dst = dst[: m*n : m*n]
	for _, c := range v.calls {
		start := end + c.begin*w
		live := (c.hi - c.lo) * w
		// The previous band and all bands before it are immutable.
		// Before the new product starts, its source for the move
		// can extend into the uninitialized raw result.
		safe := start
		if !c.add {
			safe += c.rows * w
		}
		b := c.right(dst[:safe:safe], p.right[j], w, &p.values)
		a := dst[live:start:start][: c.rows*c.d : c.rows*c.d]
		c.left(a, p.left, k)
		raw := dst[start:][: c.rows*w : c.rows*w]
		if c.add {
			single.SGEMMAdd(raw, a, b, c.rows, c.d, w, c.d)
			s.adds++
		} else {
			single.SGEMM(raw, a, b, c.rows, c.d, w, c.d)
			s.bands++
		}
		s.peak = max(s.peak, c.d)
		s.peakWords = max(s.peakWords, (m-c.begin)*w+live+len(a))
		s.left += len(a)
		s.right += live - c.keep*w
		s.calls++
	}
	for row := range m {
		bound := waveWeight(p.left, row*k, k)
		buf := dst[end+row*w:][:w]
		out := dst[row*n:][:n]
		if splitLadder2(p.rule, out, buf, bound) {
			p.fix(j, row, out, &s.roomStats)
		}
	}
	return
}
