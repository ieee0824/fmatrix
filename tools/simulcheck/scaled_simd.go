//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type scaledMode int

const (
	scaledTop scaledMode = iota
	scaledNormal
	scaledStress
	scaledWhole
)

func (p *scaledPlan) run(r *rowData, w *rowWork, j int, pair []float32, mode scaledMode) (s scaledStats) {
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
		if mode == scaledNormal {
			alert = splitScaledNormal(p, dst, src)
		} else {
			alert = splitScaledTop(p, dst, src)
		}
		if alert {
			p.repair(j, row, src, dst, mode != scaledWhole, &s)
		}
	}
	return
}

func init() { scaledMethods = makeScaled }

func makeScaled(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var bands [benchpair.Changes]*bandPlan
	var mid [benchpair.Changes]*middlePlan
	var standard, stress [benchpair.Changes]*scaledPlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		bands[j] = r.bandPlan(j, masks, true)
		mid[j] = r.middlePlan(j, masks)
		standard[j], stress[j] = r.scaledPlan(j, masks, false), r.scaledPlan(j, masks, true)
	}
	variant := func(name string, mode scaledMode) single.Method {
		return r.verify(name, w.dst, func(j int) {
			p := standard[j]
			if mode >= scaledStress {
				p = stress[j]
			}
			p.run(r, w, j, cols[j], mode)
		})
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("bands", w.dst, func(j int) { bands[j].run(r, w, j, cols[j], true) }),
		r.verify("middle", w.dst, func(j int) { mid[j].run(r, w, j, cols[j], middleSmart) }),
		variant("scaled", scaledTop),
		variant("normal", scaledNormal),
		variant("stress", scaledStress),
		variant("full", scaledWhole),
	}
}
