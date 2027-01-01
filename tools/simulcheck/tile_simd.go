//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func init() { tileMethods = makeTiles }

func (r *rowData) tiled2(dst, left, b []float32, block int, raw bool) {
	h := (r.m + 1) / 2
	for i := 0; i < h; i += block {
		j := min(i+block, h)
		start, end := i*r.k, j*r.k
		var x []float32
		if raw {
			x = left[:end-start]
			lo, rest := r.a[start:end], r.a[h*r.k:]
			hi := rest[min(start, len(rest)):min(end, len(rest))]
			shiftedInput(x, lo[:len(hi)], hi, 4096)
			expand(x[len(hi):], lo[len(hi):])
		} else {
			x = left[start:end]
		}
		l, u := dst[i*r.n:j*r.n], dst[(h+i)*r.n:(h+j)*r.n]
		single.SGEMM(u, x, b, j-i, r.k, r.n, r.k)
		twoRows(l, u)
	}
}

func makeTiles(r *rowData) []single.Method {
	w := r.work(2 * ((r.m + 1) / 2))
	block := panelRows(r.m, r.n)
	small := make([]float32, block*r.k)
	return []single.Method{
		r.verify("dense", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k)
		}),
		r.verify("tilebase", w.dst, func(j int) {
			for i := 0; i < r.m; i += 2 * block {
				size := min(2*block, r.m-i)
				single.SGEMM(w.dst[i*r.n:], w.expanded[i*r.k:], w.b[j], size, r.k, r.n, r.k)
			}
		}),
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("tile", w.dst, func(j int) { r.tiled2(w.dst, w.pair, w.b[j], block, false) }),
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
		r.verify("tileRaw", w.dst, func(j int) {
			expand(w.right, r.b[j])
			r.tiled2(w.dst, small, w.right, block, true)
		}),
	}
}
