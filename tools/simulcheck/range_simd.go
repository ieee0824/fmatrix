//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

type rangePlan struct {
	limits       digitLimits
	swaps        []exchange
	left, buffer []float32
	fallback     *triplePlan
}

// Try the largest direct lower-digit capacity first. A smaller
// spacing leaves headroom for unusually dense upper rows.
func (r *rowData) rangePlan(old *triplePlan) *rangePlan {
	m := (r.m + 2) / 3
	weights := make([]int, 3*m)
	peak := 0
	for i := range r.m {
		for _, v := range r.a[i*r.k:][:r.k] {
			if v != 0 {
				weights[i]++
			}
		}
		peak = max(peak, weights[i])
	}
	for _, d := range wideTriples {
		if peak > d.high {
			continue
		}
		swap, ok := rowOrder(weights, d.low, true)
		if !ok {
			continue
		}
		indices := make([]int, 3*m)
		for i := range indices {
			indices[i] = i
		}
		for _, s := range swap {
			indices[s.low], indices[s.high] = indices[s.high], indices[s.low]
		}
		x := make([]float32, m*r.k)
		for u, i := range indices {
			if i >= r.m {
				continue
			}
			factor := [3]int{1, d.base, d.base * d.base}[u/m]
			for j, v := range r.a[i*r.k:][:r.k] {
				x[(u%m)*r.k+j] += float32(int(v) * factor)
			}
		}
		return &rangePlan{limits: d, swaps: swap, left: x, buffer: make([]float32, r.n)}
	}
	return &rangePlan{fallback: old}
}

func (p *rangePlan) run(r *rowData, w *rowWork, j int) {
	if p.fallback != nil {
		p.fallback.run(r, w, j)
		return
	}
	m := (r.m + 2) / 3
	n := m * r.n
	hi := w.dst[2*n : 3*n]
	single.SGEMM(hi, p.left, w.b[j], m, r.k, r.n, r.k)
	splitWide3(w.dst[:n], w.dst[n:2*n], hi, float32(p.limits.base))
	for _, s := range p.swaps {
		a, b := w.dst[s.low*r.n:][:r.n], w.dst[s.high*r.n:][:r.n]
		copy(p.buffer, a)
		copy(a, b)
		copy(b, p.buffer)
	}
}

func init() { rangeMethods = makeRange }

func makeRange(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	old := r.triple(true)
	p := r.rangePlan(old)
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("three", w.dst, func(j int) { old.run(r, w, j) }),
		r.verify("wide", w.dst, func(j int) { p.run(r, w, j) }),
	}
}
