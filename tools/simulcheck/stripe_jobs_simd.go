//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { stripeMethods = makeStripe }

func makeStripe(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	fit := r.parityPlan(true)
	spare := r.carryRows()
	spare.widen(r)
	var cols [benchpair.Changes][]float32
	var four, all [benchpair.Changes]*stripePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		four[j], all[j] = r.stripe(j, 4), r.stripe(j, 12)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fit", w.dst, func(j int) { fit.run(r, w, j, false) }),
		r.verify("spare", w.dst, func(j int) { spare.run(r, w, j) }),
		r.verify("four", w.dst, func(j int) { four[j].run(r, w, j, cols[j]) }),
		r.verify("stripe", w.dst, func(j int) { all[j].run(r, w, j, cols[j]) }),
	}
}
