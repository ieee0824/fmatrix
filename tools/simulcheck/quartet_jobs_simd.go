//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { quartetMethods = makeQuartet }

func (p *quartetPlan) run(w *rowWork, j int, codes []byte, prepared bool) (s quartetStats) {
	single.SGEMM(p.product, p.left, w.b[j], p.h, p.table.k, p.n, p.table.k)
	p.table.mul(codes, prepared)
	p.decode(j, w.dst, &s)
	return
}

func quadFixedBase(k int) int {
	if k <= 1024 {
		return quad129
	}
	return quad145
}

func makeQuartet(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var lanes [benchpair.Changes]*lanePlan
	var codes [benchpair.Changes][]byte
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		lanes[j] = r.lanePlan(j, masks, false)
		codes[j] = quadCodes(r.b[j], r.k, r.n)
	}
	power, simple, fixed := r.quartets(quad32, masks), r.quartets(quad25, masks), r.quartets(quadFixedBase(r.k), masks)
	for _, p := range []*quartetPlan{power, simple, fixed} {
		p.table.prepare()
	}
	method := func(name string, p *quartetPlan, held bool) single.Method {
		return r.verify(name, w.dst, func(j int) { p.run(w, j, codes[j], held) })
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("lanes", w.dst, func(j int) { lanes[j].run(r, w, j, cols[j]) }),
		method("quartet", power, true),
		method("simple", simple, true),
		method("fixed", fixed, true),
		method("stream", power, false),
	}
}
