//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func init() { longMethods = makeLong }

type longPlan struct {
	power, wide []float32
	check       bool
}

func (r *rowData) longWork() (*longPlan, *rowWork) {
	if r.k > widePair.low || r.k <= 0 {
		panic("unsupported dot length")
	}
	h := (r.m + 1) / 2
	sz := h * r.k
	w := &rowWork{dst: make([]float32, 2*h*r.n), expanded: axisFloat(r.a)}
	for j, b := range r.b {
		w.b[j] = axisFloat(b)
	}
	p := &longPlan{power: make([]float32, sz), wide: make([]float32, sz)}
	for i := range h {
		weight := 0
		for j, v := range r.a[i*r.k:][:r.k] {
			t := i*r.k + j
			if v != 0 {
				weight++
			}
			var high int
			if t+sz < len(r.a) {
				high = int(r.a[t+sz])
			}
			p.power[t] = float32(int(v) + 4096*high)
			p.wide[t] = float32(int(v) + widePair.base*high)
		}
		if weight > 2047 {
			p.check = true
		}
	}
	return p, w
}

func (p *longPlan) product(r *rowData, w *rowWork, j int, wide bool) (repaired bool) {
	h := (r.m + 1) / 2
	n := h * r.n
	low, hi := w.dst[:n], w.dst[n:2*n]
	x := p.power
	if wide {
		x = p.wide
	}
	single.SGEMM(hi, x, w.b[j], h, r.k, r.n, r.k)
	if wide {
		splitWide2(low, hi, float32(widePair.base))
	} else if !p.check {
		twoRows(low, hi)
	} else if checkedLong(low, hi) {
		single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k)
		return true
	}
	return false
}

func makeLong(r *rowData) []single.Method {
	p, w := r.longWork()
	ref := r.referenceLoop(w)
	return []single.Method{
		ref,
		r.verify("power", w.dst, func(j int) { p.product(r, w, j, false) }),
		r.verify("wide", w.dst, func(j int) { p.product(r, w, j, true) }),
	}
}
