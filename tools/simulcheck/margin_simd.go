//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { marginMethods = makeMargin }

func (p *marginPlan) run(r *rowData, w *rowWork, j int) (st marginStats) {
	if len(p.groups) == 0 {
		st.fallback = true
		r.product2(w.dst, w.pair, w.b[j])
		return
	}
	n := r.n
	single.SGEMM(p.product, p.left, w.b[j], len(p.groups), r.k, n, r.k)
	for i, t := range p.groups {
		x, y, z := t.row[0]*n, t.row[1]*n, t.row[2]*n
		a, b, c := w.dst[x:][:n], w.dst[y:][:n], w.dst[z:][:n]
		src := p.product[i*n:][:n]
		for col := 0; col < n; col += 256 {
			end := min(col+256, n)
			lo, mid, hi, values := a[col:end], b[col:end], c[col:end], src[col:end]
			if splitMargin(lo, mid, hi, values, t.radix, t.limits.low+1, t.limits.mid+1, t.limits.raw) {
				p.rescan(t, lo, mid, hi, values, j, col, &st)
			}
		}
	}
	return
}

func makeMargin(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	fit := r.parityPlan(true)
	masks := r.supports()
	margin, balance := r.margin(masks, false), r.margin(masks, true)
	var cols [benchpair.Changes][]float32
	var stripe, aligned [benchpair.Changes]*stripePlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j], aligned[j] = r.stripe(j, 12), r.stripe(j, 11)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fit", w.dst, func(j int) { fit.run(r, w, j, false) }),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("aligned", w.dst, func(j int) { aligned[j].run(r, w, j, cols[j]) }),
		r.verify("margin", w.dst, func(j int) { margin.run(r, w, j) }),
		r.verify("balance", w.dst, func(j int) { balance.run(r, w, j) }),
	}
}
