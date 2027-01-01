//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { lanesMethods = makeLanes }

func makeLanes(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	peak := r.peakPlan(false)
	witness, solo := r.packedPeak(false, masks, false), r.packedPeak(false, masks, true)
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var lanes, broad [benchpair.Changes]*lanePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		lanes[j], broad[j] = r.lanePlan(j, masks, false), r.lanePlan(j, masks, true)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("peak", w.dst, func(j int) { peak.run(r, w, j) }),
		r.verify("witness", w.dst, func(j int) { witness.run(r, w, j) }),
		r.verify("solo", w.dst, func(j int) { solo.run(r, w, j) }),
		r.verify("lanes", w.dst, func(j int) { lanes[j].run(r, w, j, cols[j]) }),
		r.verify("broad", w.dst, func(j int) { broad[j].run(r, w, j, cols[j]) }),
	}
}
