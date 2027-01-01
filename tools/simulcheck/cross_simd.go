//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { crossMethods = makeCross }

func makeCross(r *rowData) []single.Method {
	w := &rowWork{dst: make([]float32, 2*((r.m+1)/2)*r.n), left: make([]float32, r.m*r.k), right: make([]float32, r.k*r.n)}
	enc := storeRows(r.a, r.m, r.k)
	apart, middle := crossEncodings(r.a, r.m, r.k)
	var right [benchpair.Changes][]byte
	for j := range right {
		right[j] = storePlain(r.b[j])
	}
	short := w.left[:(r.m+1)/2*r.k]
	combine := func(name string, read func([]float32, []byte), src []byte) single.Method {
		return r.verify(name, w.dst, func(j int) {
			read(short, src)
			readPlain(w.right, right[j])
			r.product2(w.dst, short, w.right)
		})
	}
	return []single.Method{
		r.verify("dense", w.dst, func(j int) {
			readPlain(w.left, enc.dense)
			readPlain(w.right, right[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		combine("apart", readApart, apart),
		combine("middle", readMiddle, middle),
		combine("one", readOne, enc.five),
		combine("five", readFive, enc.five),
	}
}
