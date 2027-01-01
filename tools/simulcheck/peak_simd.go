//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { peakMethods = makePeak }

func (p *peakPlan) run(r *rowData, w *rowWork, j int) (st peakStats) {
	if p.carryRows == nil {
		r.product2(w.dst, w.pair, w.b[j])
		return
	}
	h, n := p.h, r.n
	single.SGEMM(p.product, p.left, w.b[j], h+len(p.packets), r.k, n, r.k)
	size := h * n
	for index, pk := range p.packets {
		clear(p.verify)
		problem := false
		power := 1
		for i := pk.first; i < pk.first+pk.count; i++ {
			off := i * n
			lo, mid, hi := w.dst[off:][:n], w.dst[size+off:][:n], w.dst[2*size+off:][:n]
			src := p.product[off:][:n]
			v := p.limits[i]
			var suspect bool
			if min(v.low, v.mid) < pk.b/2+4 {
				suspect = splitGuard(lo, mid, hi, src, p.verify, pk.b, -pk.u*power, power, v)
			} else {
				suspect = splitPeak(lo, mid, hi, src, p.verify, pk.b, -pk.u*power, power, v)
			}
			if suspect {
				p.flag(i, j, src, lo, mid, &st)
				problem = true
			}
			power *= pk.m
		}
		got := p.product[(h+index)*n:][:n]
		if problem || !sameCheckRow(p.verify, got) {
			p.finish(r, w.dst, j, index, got, &st)
		}
	}
	return
}

func makePeak(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	spare := r.carryRows()
	spare.widen(r)
	peak, room := r.peakPlan(false), r.peakPlan(true)
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("spare", w.dst, func(j int) { spare.run(r, w, j) }),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("room", w.dst, func(j int) { room.run(r, w, j) }),
		r.verify("peak", w.dst, func(j int) { peak.run(r, w, j) }),
	}
}
