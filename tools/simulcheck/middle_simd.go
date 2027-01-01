//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type middleMode int

const (
	middleSmart middleMode = iota
	middleDirect
	middleOne
)

func (p *middlePlan) run(r *rowData, w *rowWork, j int, pair []float32, mode middleMode) (s middleStats) {
	if !p.ready(j, &s) {
		s.fallback = true
		single.SGEMM(w.dst, w.expanded, pair, r.m, r.k, (r.n+1)/2, r.k)
		unfoldColumns(w.dst, r.m, r.n)
		return
	}
	single.SGEMM(w.dst, w.expanded, p.packed, r.m, r.k, p.width, r.k)
	for row := r.m - 1; row >= 0; row-- {
		src := w.dst[row*p.width:][:p.width]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*r.n:][:r.n]
		var alert bool
		if mode == middleOne {
			alert = splitMiddle1(p, dst, src)
		} else {
			alert = splitMiddle4(p, dst, src)
		}
		if alert {
			p.repair(j, row, src, dst, mode != middleDirect, &s)
		}
	}
	return
}

func init() { middleMethods = makeMiddle }

func makeMiddle(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var broad [benchpair.Changes]*lanePlan
	var bands [benchpair.Changes]*bandPlan
	var mid [benchpair.Changes]*middlePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		broad[j] = r.lanePlan(j, masks, true)
		bands[j] = r.bandPlan(j, masks, true)
		mid[j] = r.middlePlan(j, masks)
	}
	variant := func(name string, mode middleMode) single.Method {
		return r.verify(name, w.dst, func(j int) { mid[j].run(r, w, j, cols[j], mode) })
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("broad", w.dst, func(j int) { broad[j].run(r, w, j, cols[j]) }),
		r.verify("bands", w.dst, func(j int) { bands[j].run(r, w, j, cols[j], true) }),
		variant("middle", middleSmart),
		variant("direct", middleDirect),
		variant("one", middleOne),
	}
}
