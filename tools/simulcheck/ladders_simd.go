//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *ladderPlan) run(w *rowWork, j int, one, full bool) (s ladderStats) {
	h, m := p.h, p.v.m
	n := (2*m + 1) * h
	if p.peak >= p.v.q {
		s.fallback = true
		single.SGEMM(w.dst, w.expanded, w.b[j], p.rows, p.k, n, p.k)
		return
	}
	single.SGEMM(w.dst, w.expanded, p.packed[j], p.rows, p.k, m*h, p.k)
	for row := p.rows - 1; row >= 0; row-- {
		src := w.dst[row*m*h:][:m*h]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*n:][:n]
		bound := p.bound[row]
		var alert bool
		switch {
		case m == 3:
			alert = splitLadderCube(p, dst, src, bound)
		case one:
			alert = splitLadder1(p, dst, src, bound)
		default:
			alert = splitLadder2(p, dst, src, bound)
		}
		if alert {
			p.repair(j, w.expanded[row*p.k:][:p.k], dst, src, bound, full, &s)
		}
	}
	return
}

func init() { laddersMethods = makeLadders }

func makeLadders(r *rowData) []single.Method {
	pair, w := r.longWork()
	ref := r.referenceLoop(w)
	p, l, c := r.laddersPlan(2, false), r.laddersPlan(2, true), r.laddersPlan(3, false)
	var cols [benchpair.Changes][]float32
	for j, b := range w.b {
		cols[j] = axisFold(b, r.k, r.n)
	}
	variant := func(name string, plan *ladderPlan, one, full bool) single.Method {
		return r.verify(name, w.dst, func(j int) { plan.run(w, j, one, full) })
	}
	return []single.Method{
		ref,
		r.verify("power", w.dst, func(j int) { pair.product(r, w, j, false) }),
		r.verify("wide", w.dst, func(j int) { pair.product(r, w, j, true) }),
		r.verify("cols", w.dst, func(j int) {
			if p.peak > 2047 {
				pair.product(r, w, j, false)
				return
			}
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		variant("ladders", p, false, false), variant("one", p, true, false),
		variant("full", p, false, true), variant("loose", l, false, false), variant("cube", c, false, false),
	}
}
