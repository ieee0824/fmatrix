//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *duetPlan) run(j int, dst, left, right []float32, one bool) (s duetStats) {
	m, k, h := p.m, p.k, p.h
	single.SGEMM(dst, left, right, m, k, 2*h, k)
	for row := m - 1; row >= 0; row-- {
		raw := dst[row*2*h:][:2*h]
		if row == 0 {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		out := dst[row*5*h:][:5*h]
		var alert bool
		if one {
			alert = splitDuet1(p.table.rule, out, raw, h)
		} else {
			alert = splitDuet2(p.table.rule, out, raw, h)
		}
		if alert {
			p.repair(j, left[row*k:][:k], out, raw, &s)
		}
	}
	return
}

func init() { duetMethods = makeDuet }

func makeDuet(r *rowData) []single.Method {
	w := r.work(r.m)
	ref := r.referenceLoop(w)
	p, f := r.duetPlan(), r.fifthPlan()
	var plainB, pairedB [benchpair.Changes][]byte
	var cols, preparedB, fifthB [benchpair.Changes][]float32
	fifthA := make([]float32, f.half*f.k)
	f.table.expandLeft(fifthA, f.left)
	for j, b := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		plainB[j], pairedB[j] = storePlain(b), storeColumns(b, r.k, r.n)
		preparedB[j] = make([]float32, 2*p.h*p.k)
		p.table.expandRight(preparedB[j], p.right[j], p.h)
		fifthB[j] = make([]float32, 4*f.h*f.k)
		f.table.expandRight(fifthB[j], f.right[j], f.h)
	}
	a := w.left[:f.half*f.k]
	b := w.right[:2*p.h*p.k]
	rightF := w.right[:4*f.h*f.k]
	paired := w.right[:p.k*r.n/2]
	variant := func(name string, one bool) single.Method {
		return r.verify(name, w.dst, func(j int) {
			readPlain(w.left, p.left)
			p.table.expandRight(b, p.right[j], p.h)
			p.run(j, w.dst, w.left, b, one)
		})
	}
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("plain5", w.dst, func(j int) {
			readPlain(w.left, p.left)
			readPlain(w.right, plainB[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("rows5", w.dst, func(j int) {
			readFive(a, f.left)
			readPlain(w.right, plainB[j])
			r.product2(w.dst, a, w.right)
		}),
		r.verify("cols5", w.dst, func(j int) {
			readPlain(w.left, p.left)
			readFive(paired, pairedB[j])
			single.SGEMM(w.dst, w.left, paired, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fifth", w.dst, func(j int) {
			f.table.expandLeft(a, f.left)
			f.table.expandRight(rightF, f.right[j], f.h)
			f.run(j, w.dst, a, rightF, false)
		}),
		r.verify("prepared", w.dst, func(j int) { p.run(j, w.dst, w.expanded, preparedB[j], false) }),
		r.verify("fixed", w.dst, func(j int) {
			p.table.expandRight(b, p.right[j], p.h)
			p.run(j, w.dst, w.expanded, b, false)
		}),
		r.verify("fixedcols", w.dst, func(j int) {
			readFive(paired, pairedB[j])
			single.SGEMM(w.dst, w.expanded, paired, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fixedfifth", w.dst, func(j int) {
			f.table.expandRight(rightF, f.right[j], f.h)
			f.run(j, w.dst, fifthA, rightF, false)
		}),
		r.verify("prefifth", w.dst, func(j int) { f.run(j, w.dst, fifthA, fifthB[j], false) }),
		variant("duet", false), variant("one", true),
	}
}
