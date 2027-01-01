//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { carryMethods = makeCarry }

func (p *carryRows) run(r *rowData, w *rowWork, j int) (st carryStats) {
	h, n := p.h, r.n
	single.SGEMM(p.product, p.left, w.b[j], h+len(p.packets), r.k, n, r.k)
	size := h * n
	for group, pk := range p.packets {
		clear(p.verify)
		power := 1
		for i := pk.first; i < pk.first+pk.count; i++ {
			off := i * n
			splitCheckRow(w.dst[off:][:n], w.dst[size+off:][:n], w.dst[2*size+off:][:n],
				p.product[off:][:n], p.verify, pk.b, -pk.u*power, power)
			power *= pk.m
		}
		got := p.product[(h+group)*n:][:n]
		if !sameCheckRow(p.verify, got) {
			for col, v := range got {
				if p.verify[col] != v {
					p.repair(r, pk, w.dst, j, col, int(v)-int(p.verify[col]), &st)
				}
			}
		}
	}
	return
}

func makeCarry(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	p := r.energyPlan()
	check := r.checkRows()
	fit := r.parityPlan(true)
	carry, fresh := r.carryRows(), r.carryRows()
	spare := r.carryRows()
	spare.widen(r)
	gram, rep := p.setupScratch(), p.scratchRepair()
	p.prepareLeft(r, w, gram)
	var cols [benchpair.Changes][]float32
	for j := range cols {
		p.prepareRight(r, w, gram, j)
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fit", w.dst, func(j int) { fit.run(r, w, j, false) }),
		r.verify("checkrow", w.dst, func(j int) { check.run(r, w, j) }),
		r.verify("energy", w.dst, func(j int) { p.run(r, w, j, rep, true) }),
		r.verify("carry", w.dst, func(j int) { carry.run(r, w, j) }),
		r.verify("spare", w.dst, func(j int) { spare.run(r, w, j) }),
		r.verify("fresh", w.dst, func(j int) { fresh.pack(r); fresh.run(r, w, j) }),
	}
}
