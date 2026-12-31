//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func init() { scatterMethods = makeScatter }

// Consecutive groups with the same destination strides can be decoded
// together. The input slice coincides with exactly one output slice.
type rowSpan struct{ start, low, middle, high, size int }

type scatterPlan struct {
	base  float32
	spans []rowSpan
	left  []float32
	reuse *rangePlan
}

func (r *rowData) scatterPlan(ref *rangePlan, levels []digitLimits) *scatterPlan {
	height := (r.m + 2) / 3
	weights := make([]int, 3*height)
	for i, v := range r.a {
		if v != 0 {
			weights[i/r.k]++
		}
	}
	d, layout := selectLevel(weights, levels)
	if d.base == 0 && ref.fallback == nil {
		panic("lost feasible assignment")
	}
	if d == ref.limits && len(ref.swaps) == 0 {
		// Reuse the unmodified plan for a direct, ordered result
		// or when the same fallback is needed for both candidates.
		return &scatterPlan{reuse: ref, base: float32(d.base)}
	}
	b := d.base
	p := &scatterPlan{base: float32(b), left: make([]float32, height*r.k)}
	for i, group := range layout {
		for digit, row := range group {
			if row >= r.m {
				continue
			}
			factor := [3]int{1, b, b * b}[digit]
			for j, v := range r.a[row*r.k:][:r.k] {
				p.left[i*r.k+j] += float32(int(v) * factor)
			}
		}
		l, m, h := group[0]*r.n, group[1]*r.n, group[2]*r.n
		if len(p.spans) > 0 {
			end := &p.spans[len(p.spans)-1]
			if l == end.low+end.size && m == end.middle+end.size && h == end.high+end.size {
				end.size += r.n
				continue
			}
		}
		p.spans = append(p.spans, rowSpan{(i + 2*height) * r.n, l, m, h, r.n})
	}
	return p
}

func (p *scatterPlan) run(r *rowData, w *rowWork, j int) {
	if p.reuse != nil {
		p.reuse.run(r, w, j)
		return
	}
	height := (r.m + 2) / 3
	dst := w.dst
	single.SGEMM(dst[2*height*r.n:3*height*r.n], p.left, w.b[j], height, r.k, r.n, r.k)
	for _, span := range p.spans {
		splitWide3To(dst[span.low:][:span.size], dst[span.middle:][:span.size], dst[span.high:][:span.size], dst[span.start:][:span.size], p.base)
	}
}

func makeScatter(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	old := r.triple(true)
	wide := r.rangePlan(old)
	p := r.scatterPlan(wide, wideTriples[:])
	full := r.scatterPlan(wide, tripleLevels[:])
	return []single.Method{
		ref,
		r.verify("three", w.dst, func(j int) { old.run(r, w, j) }),
		r.verify("wide", w.dst, func(j int) { wide.run(r, w, j) }),
		r.verify("scatter", w.dst, func(j int) { p.run(r, w, j) }),
		r.verify("levels", w.dst, func(j int) { full.run(r, w, j) }),
	}
}
