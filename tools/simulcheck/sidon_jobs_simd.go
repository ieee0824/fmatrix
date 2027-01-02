//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type sidonSuite struct {
	masks        *overlapMasks
	cols         [benchpair.Changes][]float32
	scaled       [benchpair.Changes]*scaledPlan
	adjacent     *adjacentPlan
	sidon, cubic [benchpair.Changes]*sidonPlan
	eleven       [benchpair.Changes]*elevenPlan
}

func (r *rowData) sidonSuite(w *rowWork) *sidonSuite {
	m := r.supports()
	g := &sidonSuite{masks: m, adjacent: r.adjacentPlan(m, false)}
	a, b := sidonWeights(), cubicWeights()
	for j := range r.b {
		g.cols[j] = axisFold(w.b[j], r.k, r.n)
		g.scaled[j] = r.scaledPlan(j, m, false)
		g.sidon[j] = r.sidonPlan(j, m, a, 44)
		g.cubic[j] = r.sidonPlan(j, m, b, 44)
		g.eleven[j] = r.elevenPlan(j, m)
	}
	return g
}

func init() { sidonMethods = makeSidon }

func makeSidon(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	g := r.sidonSuite(w)
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, g.cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("scaled", w.dst, func(j int) { g.scaled[j].run(r, w, j, g.cols[j], scaledTop) }),
		r.verify("adjacent", w.dst, func(j int) { g.adjacent.run(r, w, j, g.cols[j], adjacentBoth) }),
		r.verify("sidon", w.dst, func(j int) { g.sidon[j].run(w, j, false) }),
		r.verify("cubic", w.dst, func(j int) { g.cubic[j].run(w, j, false) }),
		r.verify("eleven", w.dst, func(j int) { g.eleven[j].run(w, j) }),
		r.verify("whole", w.dst, func(j int) { g.sidon[j].run(w, j, true) }),
		r.verify("rebound", w.dst, func(j int) {
			g.sidon[j].bounds(j)
			g.sidon[j].run(w, j, false)
		}),
		r.verify("fresh", w.dst, func(j int) {
			g.sidon[j].prepare(r.b[j])
			g.sidon[j].bounds(j)
			g.sidon[j].run(w, j, false)
		}),
		r.verify("scalein", w.dst, func(j int) {
			p := g.scaled[j]
			p.pending = p.pending[:0]
			p.prepare(r.k, r.b[j], g.masks.columns[j])
			p.run(r, w, j, g.cols[j], scaledTop)
		}),
		r.verify("elevenin", w.dst, func(j int) {
			g.eleven[j].prepare(r.b[j])
			g.eleven[j].run(w, j)
		}),
	}
}
