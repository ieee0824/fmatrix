//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *fifthPlan) run(j int, dst, left, right []float32, one bool) (s fifthStats) {
	half, k, h := p.half, p.k, p.h
	n := 5 * h
	single.SGEMM(dst, left, right, half, k, 4*h, k)
	for row := half - 1; row >= 0; row-- {
		raw := dst[row*4*h:][:4*h]
		if row < 4 {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		x, y := dst[row*n:][:n], dst[(row+half)*n:][:n]
		var alert bool
		if one {
			alert = splitFifth1(p, x, y, raw)
		} else {
			alert = splitFifth2(p, x, y, raw)
		}
		if alert {
			p.repair(j, left[row*k:][:k], x, y, raw, &s)
		}
	}
	return
}

func init() { fifthMethods = makeFifth }

func makeFifth(r *rowData) []single.Method {
	w := r.work(r.m)
	ref := r.referenceLoop(w)
	p := r.fifthPlan()
	plain := storePlain(r.a)
	var plainB, pairedB [benchpair.Changes][]byte
	var cols, preparedB [benchpair.Changes][]float32
	preparedA := make([]float32, p.half*p.k)
	p.table.expandLeft(preparedA, p.left)
	for j, b := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		plainB[j], pairedB[j] = storePlain(b), storeColumns(b, r.k, r.n)
		preparedB[j] = make([]float32, 4*p.h*p.k)
		p.table.expandRight(preparedB[j], p.right[j], p.h)
	}
	a := w.left[:p.half*p.k]
	b := w.right[:4*p.h*p.k]
	paired := w.right[:p.k*r.n/2]
	variant := func(name string, one bool) single.Method {
		return r.verify(name, w.dst, func(j int) {
			p.table.expandLeft(a, p.left)
			p.table.expandRight(b, p.right[j], p.h)
			p.run(j, w.dst, a, b, one)
		})
	}
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("plain5", w.dst, func(j int) {
			readPlain(w.left, plain)
			readPlain(w.right, plainB[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("rows5", w.dst, func(j int) {
			readFive(a, p.left)
			readPlain(w.right, plainB[j])
			r.product2(w.dst, a, w.right)
		}),
		r.verify("cols5", w.dst, func(j int) {
			readPlain(w.left, plain)
			readFive(paired, pairedB[j])
			single.SGEMM(w.dst, w.left, paired, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("prepared", w.dst, func(j int) { p.run(j, w.dst, preparedA, preparedB[j], false) }),
		r.verify("fixed", w.dst, func(j int) {
			p.table.expandRight(b, p.right[j], p.h)
			p.run(j, w.dst, preparedA, b, false)
		}),
		r.verify("fixedcols", w.dst, func(j int) {
			readFive(paired, pairedB[j])
			single.SGEMM(w.dst, w.expanded, paired, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		variant("fifth", false), variant("one", true),
	}
}
