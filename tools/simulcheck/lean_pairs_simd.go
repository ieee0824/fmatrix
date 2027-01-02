//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

// The 2-to-1 row control interleaves the top and bottom half of A
// in five-trit bytes. K*4097 < 2^24, so all partial sums are exact.
// A residual of magnitude <=512 is unique since K+512 < 4096.
func (p *leanPlan) rowPair(dst []float32, left []byte, j int) (s leanStats) {
	m, k, n := p.m, p.k, p.n
	h := m / 2
	cap := h * n / (h + n)
	if m%2 != 0 || cap < 1 {
		panic("row pair dimensions")
	}
	raw, work := dst[h*n:m*n:m*n], dst[:h*n:h*n]
	for at := 0; at < k; {
		d := waveChunk(k-at, cap, true)
		a, b := work[:h*d:h*d], work[h*d:][:d*n:d*n]
		for i := range h {
			readFiveAt(a[i*d:][:d], left, i*k+at)
		}
		readPlain(b, p.right[j][at*(n/5):])
		if at == 0 {
			single.SGEMM(raw, a, b, h, d, n, d)
		} else {
			single.SGEMMAdd(raw, a, b, h, d, n, d)
			s.adds++
		}
		s.peak = max(s.peak, d)
		s.calls++
		at += d
	}
	s.left, s.right = h*k, k*n
	s.live = h*n + (h+n)*s.peak
	for row := range h {
		x, y := dst[row*n:][:n], raw[row*n:][:n]
		if !twistPairsChecked(x, y, y, false) {
			continue
		}
		// On rejection, even a partly overwritten row can be
		// restored from the original compressed operands.
		clear(x)
		clear(y)
		var pair [1]float32
		for z := range k {
			readFiveAt(pair[:], left, row*k+z)
			high := (int(pair[0]) + 2048) >> 12
			low := pair[0] - float32(4096*high)
			for col, v := range p.right[j][z*(n/5):][:(n / 5)] {
				for j, u := range tritTable[v] {
					x[5*col+j] += low * u
					y[5*col+j] += float32(high) * u
				}
			}
		}
		s.groups += n
	}
	return
}
