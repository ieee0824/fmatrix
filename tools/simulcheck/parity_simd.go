//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { parityMethods = makeParity }

func (p *parityPlan) run(r *rowData, w *rowWork, j int, restart bool) (stats parityStats) {
	height, n := p.height, r.n
	size := height * n
	dst := w.dst
	packed := dst[2*size : 3*size]
	if p.split > 0 {
		packed = p.extra
	}
	single.SGEMM(packed, p.left, w.b[j], height+p.split, r.k, n, r.k)
	for i := range height {
		begin := i * n
		lo, mid, hi := dst[begin:][:n], dst[size+begin:][:n], dst[2*size+begin:][:n]
		src := packed[begin:][:n]
		if extra := p.extraRow[i]; extra != 0 {
			twoRowsTo(lo, mid, src)
			copy(hi, packed[(height+extra-1)*n:][:n])
			continue
		}
		q := p.radix[i]
		if splitOdd(lo, mid, hi, src, q, q.low-p.weight[i], q.middle-p.weight[i+height]) {
			if restart {
				r.product2(dst, w.pair, w.b[j])
				stats.restart = true
				return
			}
			p.repairRow(lo, mid, hi, i, j, &stats)
		}
	}
	return
}

func makeParity(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	old := r.triple(true)
	p, fit := r.parityPlan(false), r.parityPlan(true)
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
		r.verify("three", w.dst, func(j int) { old.run(r, w, j) }),
		r.verify("restart", w.dst, func(j int) { p.run(r, w, j, true) }),
		r.verify("parity", w.dst, func(j int) { p.run(r, w, j, false) }),
		r.verify("fit", w.dst, func(j int) { fit.run(r, w, j, false) }),
	}
}
