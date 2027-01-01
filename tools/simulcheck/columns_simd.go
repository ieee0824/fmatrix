//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { columnMethods = makeColumns }

// SGEMM writes consecutive rows with stride ceil(n/2) into the beginning
// of dst. Expand from the last row to the first, so each final row starts
// at or after all still unread rows. For odd n the unmatched low digit
// can alias the first destination word of row 1. Save it before writing.
func unfoldColumns(dst []float32, m, n int) {
	h := (n + 1) / 2
	for i := m - 1; i >= 0; i-- {
		src := dst[i*h:][:h]
		out := dst[i*n:][:n]
		if n%2 != 0 {
			last := src[h-1]
			twoRowsTo(out[:n-h], out[h:], src[:n-h])
			out[h-1] = last
		} else {
			twoRowsTo(out[:h], out[h:], src)
		}
	}
}

func makeColumns(r *rowData) []single.Method {
	w := r.work(2 * ((r.m + 1) / 2))
	ref := r.referenceLoop(w)
	var cols [benchpair.Changes][]float32
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	return []single.Method{
		ref,
		r.verify("go", w.dst, func(j int) { single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k) }),
		r.verify("rows", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
	}
}
