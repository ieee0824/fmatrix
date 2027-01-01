//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"simd"
)

// Compare exact integer-valued floats. A nonzero difference is never
// rounded to zero, even if its magnitude happens to exceed 2^24.
func sameCheckRow(a, b []float32) bool {
	w := simd.Float32s{}.Len()
	n := len(a)
	b = b[:n]
	var v0, v1, v2, v3 simd.Float32s
	i := 0
	for ; i+4*w <= n; i += 4 * w {
		x, y := a[i:i+4*w:i+4*w], b[i:i+4*w:i+4*w]
		v0 = v0.Max(simd.LoadFloat32s(x).Sub(simd.LoadFloat32s(y)).Abs())
		v1 = v1.Max(simd.LoadFloat32s(x[w:]).Sub(simd.LoadFloat32s(y[w:])).Abs())
		v2 = v2.Max(simd.LoadFloat32s(x[2*w:]).Sub(simd.LoadFloat32s(y[2*w:])).Abs())
		v3 = v3.Max(simd.LoadFloat32s(x[3*w:]).Sub(simd.LoadFloat32s(y[3*w:])).Abs())
	}
	var lanes [16]float32
	v0.Max(v1).Max(v2.Max(v3)).Store(lanes[:])
	for _, x := range lanes[:w] {
		if x != 0 {
			return false
		}
	}
	for ; i < n; i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (p *checkRows) run(r *rowData, w *rowWork, j int) (st checkStats) {
	if p.fallback {
		r.product2(w.dst, w.pair, w.b[j])
		st.fallback = true
		return
	}
	h, n := p.height, p.n
	single.SGEMM(p.product, p.left, w.b[j], h+p.packets, r.k, n, r.k)
	size := h * n
	for group := range p.packets {
		start := group * p.per
		end := min(h, start+p.per)
		clear(p.verify)
		scale := 1
		for i := start; i < end; i++ {
			off := i * n
			splitCheckRow(w.dst[off:][:n], w.dst[size+off:][:n], w.dst[2*size+off:][:n],
				p.product[off:][:n], p.verify, p.base[i], scale, p.mod*scale)
			scale *= p.mod * p.mod
		}
		got := p.product[(h+group)*n:][:n]
		if !sameCheckRow(p.verify, got) {
			for col, x := range got {
				if p.verify[col] != x {
					p.peel(r, w.dst, j, start, end, col, int(x)-int(p.verify[col]), &st)
				}
			}
		}
	}
	return
}
