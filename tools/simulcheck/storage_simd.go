//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { storageMethods = makeStorage }

// Target 128 KiB of packed output. Use a multiple of 32 rows,
// never fewer than 32 unless the input itself is shorter.
func panelRows(m, n int) int {
	if m < 1 || n < 1 {
		panic("empty shape")
	}
	return min((m+1)/2, max(32, 32*((32768/n)/32)))
}

func (r *rowData) fromPanels(dst, small, b []float32, enc []byte, block int) {
	h := (r.m + 1) / 2
	for i := 0; i < h; i += block {
		j := min(i+block, h)
		x := small[:(j-i)*r.k]
		readFiveAt(x, enc, i*r.k)
		l, u := dst[i*r.n:j*r.n], dst[(h+i)*r.n:(h+j)*r.n]
		single.SGEMM(u, x, b, j-i, r.k, r.n, r.k)
		twoRows(l, u)
	}
}

func makeStorage(r *rowData) []single.Method {
	w := &rowWork{dst: make([]float32, 2*((r.m+1)/2)*r.n), left: make([]float32, r.m*r.k), right: make([]float32, r.k*r.n)}
	enc := storeRows(r.a, r.m, r.k)
	var right [benchpair.Changes][]byte
	for j := range right {
		right[j] = storePlain(r.b[j])
	}
	short := w.left[:(r.m+1)/2*r.k]
	block := panelRows(r.m, r.n)
	small := make([]float32, block*r.k)
	return []single.Method{
		r.verify("dense", w.dst, func(j int) {
			readPlain(w.left, enc.dense)
			readPlain(w.right, right[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("five", w.dst, func(j int) {
			readFive(short, enc.five)
			readPlain(w.right, right[j])
			r.product2(w.dst, short, w.right)
		}),
		r.verify("four", w.dst, func(j int) {
			readFour(short, enc.four)
			readPlain(w.right, right[j])
			r.product2(w.dst, short, w.right)
		}),
		r.verify("panel", w.dst, func(j int) {
			readPlain(w.right, right[j])
			r.fromPanels(w.dst, small, w.right, enc.five, block)
		}),
		r.verify("denseRaw", w.dst, func(j int) {
			expand(w.left, r.a)
			expand(w.right, r.b[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("twoRaw", w.dst, func(j int) {
			pairRows(short, r.a, r.m, r.k)
			expand(w.right, r.b[j])
			r.product2(w.dst, short, w.right)
		}),
	}
}
