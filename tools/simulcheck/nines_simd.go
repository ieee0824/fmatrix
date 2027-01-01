//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { ninesMethods = makeNines }

func makeNines(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var bands [benchpair.Changes]*bandPlan
	var scaled [benchpair.Changes]*scaledPlan
	var plans [4][benchpair.Changes]*middlePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		bands[j] = r.bandPlan(j, masks, true)
		scaled[j] = r.scaledPlan(j, masks, false)
		for i := range plans {
			plans[i][j] = r.middleAs(j, masks, i >= 2, i%2 == 0)
		}
	}
	variant := func(i int, name string) single.Method {
		return r.verify(name, w.dst, func(j int) { plans[i][j].run(r, w, j, cols[j], middleSmart) })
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
		r.verify("scaled", w.dst, func(j int) { scaled[j].run(r, w, j, cols[j], scaledTop) }),
		variant(0, "middle"), variant(1, "eight"), variant(2, "nines"), variant(3, "tight"),
	}
}
