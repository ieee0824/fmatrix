//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type adjacentMode int

const (
	adjacentBoth adjacentMode = iota
	adjacentOne
	adjacentBinary
	adjacentFull
)

func (p *adjacentPlan) run(r *rowData, w *rowWork, j int, pair []float32, mode adjacentMode) (s adjacentStats) {
	if !p.ready {
		s.fallback = true
		single.SGEMM(w.dst, w.expanded, pair, r.m, r.k, (r.n+1)/2, r.k)
		unfoldColumns(w.dst, r.m, r.n)
		return
	}
	h, n := p.h, r.n
	single.SGEMM(w.dst, p.left, p.right[j], p.half, r.k, 3*h, r.k)
	for row := p.half - 1; row >= 0; row-- {
		raw := w.dst[row*3*h:][:3*h]
		// In place, the first three output rows start inside their
		// corresponding input row. A single short scratch row suffices.
		if row < 3 {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		x, y := w.dst[row*n:][:n], w.dst[(row+p.half)*n:][:n]
		limit := p.v.d - p.masks.weight[row+p.half] - 1
		var alert bool
		if mode == adjacentOne {
			alert = splitAdjacent1(p, x, y, raw, limit)
		} else {
			alert = splitAdjacent2(p, x, y, raw, limit)
		}
		if alert {
			p.repair(j, row, x, y, raw, mode == adjacentFull, &s)
		}
	}
	return
}

func init() { adjacentMethods = makeAdjacent }

func makeAdjacent(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var bands [benchpair.Changes]*bandPlan
	var mid [benchpair.Changes]*middlePlan
	var scale [benchpair.Changes]*scaledPlan
	standard, power := r.adjacentPlan(masks, false), r.adjacentPlan(masks, true)
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		bands[j] = r.bandPlan(j, masks, true)
		mid[j] = r.middlePlan(j, masks)
		scale[j] = r.scaledPlan(j, masks, false)
	}
	variant := func(name string, mode adjacentMode) single.Method {
		return r.verify(name, w.dst, func(j int) {
			p := standard
			if mode >= adjacentBinary {
				p = power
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
		r.verify("scaled", w.dst, func(j int) { scale[j].run(r, w, j, cols[j], scaledTop) }),
		variant("adjacent", adjacentBoth),
		variant("one", adjacentOne),
		variant("binary", adjacentBinary),
		variant("full", adjacentFull),
	}
}
