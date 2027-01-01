//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmatrix/tools/digitwork"
)

func init() { wordMethods = makeWordMethods }

func makeWordMethods(r *rowData) []single.Method {
	w := r.work(2 * ((r.m + 1) / 2))
	ref := r.referenceLoop(w)
	var cols [benchpair.Changes][]float32
	var full, screened, staged [benchpair.Changes]*digitwork.Right
	d := 8
	if r.k > 224 {
		d = 9
	}
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		full[j] = digitwork.NewRight(r.b[j], r.k, r.n, 0)
		screened[j] = digitwork.NewRight(r.b[j], r.k, r.n, d)
		staged[j] = digitwork.NewStagedRight(r.b[j], r.k, r.n)
	}
	five := digitwork.NewLeft(r.a, r.m, r.k)
	byWord := func(name string, l *digitwork.Left, rights [benchpair.Changes]*digitwork.Right) single.Method {
		work := l.Scratch()
		return r.verify(name, w.dst, func(j int) {
			work.Mul(w.dst[:r.m*r.n], l, rights[j])
		})
	}
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		byWord("unit", digitwork.SingleLeft(r.a, r.m, r.k), screened),
		byWord("full", five, full),
		byWord("guarded", five, screened),
		byWord("staged", five, staged),
	}
}
