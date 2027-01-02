//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *sixPlan) run(w *rowWork, j int, energy, top bool) (st sixStats) {
	width, n, m := p.width, 3*p.h, len(p.m.weight)
	single.SGEMM(w.dst, w.expanded, p.packed, m, p.k, width, p.k)
	for row := m - 1; row >= 0; row-- {
		src := w.dst[row*width:][:width]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*n:][:n]
		start := p.m.weight[row] * p.q
		var threshold []float32
		var alert bool
		if energy {
			threshold = p.energy[start:][:p.q]
			alert = splitSixEnergy(p, dst, src, threshold)
		} else {
			threshold = p.limit[start:][:p.q]
			alert = splitSixMax(p, dst, src, threshold)
		}
		if alert {
			p.repair(j, row, dst, src, threshold, p.bounds[start:][:p.q], top, &st)
		}
	}
	return
}

type sixSuite struct {
	cols                        [benchpair.Changes][]float32
	scaled                      [benchpair.Changes]*scaledPlan
	coarse, full                [benchpair.Changes]*sidonPlan
	adaptive, old, wide, binary [benchpair.Changes]*sixPlan
}

func (r *rowData) sixSuite(w *rowWork) *sixSuite {
	m, g := r.supports(), &sixSuite{}
	a, b := sidonWeights(), cubicWeights()
	for j := range r.b {
		g.cols[j] = axisFold(w.b[j], r.k, r.n)
		g.scaled[j] = r.scaledPlan(j, m, false)
		g.coarse[j] = r.sidonPlan(j, m, a, 44)
		g.full[j] = r.sidonPlan(j, m, b, 44)
		g.old[j] = r.sixPlan(j, m, 408)
		g.wide[j] = r.sixPlan(j, m, 460)
		g.binary[j] = r.sixPlan(j, m, 2)
		switch sixChoice(r.k, 0).b {
		case 408:
			g.adaptive[j] = g.old[j]
		case 460:
			g.adaptive[j] = g.wide[j]
		default:
			g.adaptive[j] = r.sixPlan(j, m, 0)
		}
	}
	return g
}
func init() { sixsumMethods = makeSixsum }
func makeSixsum(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	g := r.sixSuite(w)
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, g.cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("scaled", w.dst, func(j int) { g.scaled[j].run(r, w, j, g.cols[j], scaledTop) }),
		r.verify("cubic", w.dst, func(j int) { g.full[j].run(w, j, false) }),
		r.verify("sidon", w.dst, func(j int) { g.coarse[j].run(w, j, false) }),
		r.verify("sixsum", w.dst, func(j int) { g.adaptive[j].run(w, j, true, true) }),
		r.verify("maxsix", w.dst, func(j int) { g.adaptive[j].run(w, j, false, true) }),
		r.verify("base408", w.dst, func(j int) { g.old[j].run(w, j, false, true) }),
		r.verify("fixed460", w.dst, func(j int) { g.wide[j].run(w, j, true, true) }),
		r.verify("eachsix", w.dst, func(j int) { g.old[j].run(w, j, false, false) }),
		r.verify("binary", w.dst, func(j int) { g.binary[j].run(w, j, false, false) }),
	}
}
