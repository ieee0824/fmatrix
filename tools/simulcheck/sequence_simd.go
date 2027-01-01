//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { sequenceMethods = makeSequence }

// Give the ordinary product the same four ordered inputs but move
// the whole repetition loop into C. The single output is overwritten
// after each query in exactly the same way as the packed callers.
func (r *rowData) referenceLoop(w *rowWork) single.Method {
	size := r.k * r.n
	b := make([]float32, (2*benchpair.Changes-1)*size)
	for j := 0; j < 2*benchpair.Changes-1; j++ {
		copy(b[j*size:], w.b[j%benchpair.Changes])
	}
	for j := range w.b {
		w.b[j] = b[j*size:][:size:size]
	}
	s := func(j int) func(int) {
		return single.BLASSequence(w.dst, w.expanded, b[j*size:], r.m, r.k, r.n, r.k, false, benchpair.Changes)
	}
	for j := range w.b {
		f := s(j)
		want := r.want[(j+benchpair.Changes-1)%benchpair.Changes]
		for _, reps := range []int{1, 2} {
			for i := range w.dst {
				w.dst[i] = 9999
			}
			f(reps)
			for i, v := range want {
				if w.dst[i] != float32(v) {
					panic("sequence result")
				}
			}
		}
	}
	loop := s(0)
	return single.Method{Name: "dense", Run: func() { loop(1) }, Batch: loop}
}

func makeSequence(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	p := r.triple(true)
	return []single.Method{
		ref,
		r.verify("go", w.dst, func(j int) { single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k) }),
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("three", w.dst, func(j int) { p.run(r, w, j) }),
	}
}
