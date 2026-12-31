//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { rowMethods = makeRows }

func pairRows(left []float32, src []int8, m, k int) {
	if m < 1 || k < 1 || k > 2047 || m*k != len(src) {
		panic("row shape outside direct bound")
	}
	size := (m + 1) / 2 * k
	left = left[:size]
	x, y := src[:size], src[size:]
	shiftedInput(left, x[:len(y)], y, 4096)
	expand(left[len(y):], x[len(y):])
}

func (r *rowData) product2(dst, packed, b []float32) {
	m := (r.m + 1) / 2
	size := m * r.n
	hi := dst[size : 2*size]
	single.SGEMM(hi, packed, b, m, r.k, r.n, r.k)
	twoRows(dst[:size], hi)
}

type rowWork struct {
	dst, left, right, expanded, pair []float32
	b                                [benchpair.Changes][]float32
}

func (r *rowData) work(rows int) *rowWork {
	w := &rowWork{
		dst:  make([]float32, rows*r.n),
		left: make([]float32, r.m*r.k), right: make([]float32, r.k*r.n),
		expanded: make([]float32, r.m*r.k), pair: make([]float32, (r.m+1)/2*r.k),
	}
	expand(w.expanded, r.a)
	pairRows(w.pair, r.a, r.m, r.k)
	for j := range w.b {
		w.b[j] = make([]float32, r.k*r.n)
		expand(w.b[j], r.b[j])
	}
	return w
}

func makeRows(r *rowData) []single.Method {
	w := r.work(2 * ((r.m + 1) / 2))
	return []single.Method{
		r.verify("dense", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k)
		}),
		r.verify("two", w.dst, func(j int) {
			r.product2(w.dst, w.pair, w.b[j])
		}),
		r.verify("denseRaw", w.dst, func(j int) {
			expand(w.left, r.a)
			expand(w.right, r.b[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("twoRaw", w.dst, func(j int) {
			pairRows(w.left, r.a, r.m, r.k)
			expand(w.right, r.b[j])
			r.product2(w.dst, w.left, w.right)
		}),
	}
}
