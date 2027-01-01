//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *wavesPlan) runWaves(dst, external []float32, j int, mode wavesMode) (s wavesStats) {
	m, k, n, l := p.m, p.k, p.n, p.l
	dst = dst[: m*n : m*n]
	end := m * (n - l)
	if mode == wavesResident {
		var b []float32
		slot := 0
		if p.fits() {
			b = dst[: k*l : k*l]
			slot = k * l
		} else {
			b = external[: k*l : k*l]
		}
		p.rightPanel(b, j)
		for rem := m; rem > 0; {
			rows := p.residentRows(rem)
			rem -= rows
			start := end + rem*l
			var a []float32
			if end < k {
				a = external[k*l:][:k:k]
			} else {
				a = dst[slot:start:start]
				a = a[: rows*k : rows*k]
			}
			readRoomPanel(a, p.left, rem*k)
			single.SGEMM(dst[start:][:rows*l:rows*l], a, b, rows, k, l, k)
			s.peak = max(s.peak, rows)
			s.calls++
		}
	} else {
		full, balanced := p.capacity(mode)
		work := dst[:end:end]
		if mode == wavesOutside || mode == wavesSingle {
			work = external
		}
		result := dst[end:]
		for at := 0; at < k; {
			d := waveChunk(k-at, full, balanced)
			a, b := work[:m*d:m*d], work[m*d:][:d*l:d*l]
			p.panels(a, b, j, at, d)
			if at == 0 {
				single.SGEMM(result, a, b, m, d, l, d)
			} else {
				single.SGEMMAdd(result, a, b, m, d, l, d)
			}
			s.peak = max(s.peak, d)
			s.calls++
			at += d
		}
	}
	for row := range m {
		bound := waveWeight(p.left, row*k, k)
		s.support = max(bound, s.support)
		buf := dst[end+row*l:][:l]
		out := dst[row*n:][:n]
		if splitLadder2(p.rule, out, buf, bound) {
			p.fix(j, row, out, &s.roomStats)
		}
	}
	return
}

// Two columns per float from five-trit bytes. Above depth 2047 the
// residual check guarantees a unique low digit: 3072+512 < 4096.
// On rejection the same two-column buffer still contains the inputs.
// Expand it in reverse and redo the ordinary product.
func wavePairs(dst, a, b []float32, src, pairs []byte, m, k, n int) bool {
	h := n / 2
	readPlain(a, src)
	readFive(b[:k*h], pairs)
	single.SGEMM(dst, a, b, m, k, h, k)
	if k <= 2047 {
		unfoldColumns(dst, m, n)
		return false
	}
	for row := m - 1; row >= 0; row-- {
		out := dst[row*n:][:n]
		if twistPairsChecked(out[:h], out[h:], dst[row*h:][:h], false) {
			unfoldColumns(b, k, n)
			single.SGEMM(dst, a, b, m, k, n, k)
			return true
		}
	}
	return false
}

func init() { wavesMethods = makeWaves }

func makeWaves(r *rowData) []single.Method {
	p, w := r.wavesPlan(), r.partWork()
	ref := r.referenceLoop(w)
	a, b := make([]float32, r.m*r.k), make([]float32, r.k*r.n)
	var plain, paired [benchpair.Changes][]byte
	for i, v := range r.b {
		plain[i] = storePlain(v)
		paired[i] = storeColumns(v, r.k, r.n)
	}
	variant := func(name string, mode wavesMode) single.Method {
		var work []float32
		if extra := p.extra(mode); extra > 0 {
			work = make([]float32, extra)
		}
		return r.verify(name, w.dst, func(j int) { p.runWaves(w.dst, work, j, mode) })
	}
	return []single.Method{
		ref,
		r.verify("plain5", w.dst, func(j int) {
			readPlain(a, p.left)
			readPlain(b, plain[j])
			single.SGEMM(w.dst, a, b, r.m, r.k, r.n, r.k)
		}),
		r.verify("cols5", w.dst, func(j int) { wavePairs(w.dst, a, b, p.left, paired[j], r.m, r.k, r.n) }),
		variant("waves", wavesBalanced), variant("aligned", wavesAligned), variant("small", wavesSmall),
		variant("outside", wavesOutside), variant("single", wavesSingle), variant("resident", wavesResident),
	}
}
