//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { chainMethods = makeChain }

func makeChain(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	p := r.chainPlan()
	fixed, carry := r.independentChecks(), r.carryRows()
	carry.widen(r)
	var cols [benchpair.Changes][]float32
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fixed", w.dst, func(j int) { fixed.run(r, w, j) }),
		r.verify("spare", w.dst, func(j int) { carry.run(r, w, j) }),
		r.verify("chain", w.dst, func(j int) { p.run(r, w, j) }),
	}
}
