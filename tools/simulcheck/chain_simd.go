//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"simd"
)

// Add 29*U_j-U_{j-1} to the already computed outer projection. All
// products and partial sums have absolute value below 2^24. The first
// triple's high digit has coefficient zero.
func chainUpdate(out, prev, x0, y0, x1, y1, z1, x2, y2, z2 []float32) {
	w := simd.Float32s{}.Len()
	n := len(out)
	prev, x0, y0, x1 = prev[:n], x0[:n], y0[:n], x1[:n]
	y1, z1, x2, y2, z2 = y1[:n], z1[:n], x2[:n], y2[:n], z2[:n]
	seven, neg2 := simd.BroadcastFloat32s(7), simd.BroadcastFloat32s(-2)
	six, neg3 := simd.BroadcastFloat32s(6), simd.BroadcastFloat32s(-3)
	neg48, v465 := simd.BroadcastFloat32s(-48), simd.BroadcastFloat32s(465)
	mul := simd.BroadcastFloat32s(29)
	i := 0
	for ; i+w <= n; i += w {
		a := simd.LoadFloat32s(x0[i:]).MulAdd(seven, simd.LoadFloat32s(y0[i:]).Mul(neg2))
		b := simd.LoadFloat32s(x1[i:]).MulAdd(six, simd.LoadFloat32s(y1[i:]).Add(simd.LoadFloat32s(z1[i:])).Mul(neg3))
		c := simd.LoadFloat32s(x2[i:]).MulAdd(neg48, simd.LoadFloat32s(y2[i:]).Mul(v465))
		v := simd.LoadFloat32s(z2[i:]).MulAdd(six, c).Add(a.Add(b))
		v.MulAdd(mul, simd.LoadFloat32s(out[i:]).Sub(simd.LoadFloat32s(prev[i:]))).Store(out[i:])
		v.Store(prev[i:])
	}
	for ; i < n; i++ {
		v := 7*x0[i] - 2*y0[i] + 6*x1[i] - 3*(y1[i]+z1[i]) - 48*x2[i] + 465*y2[i] + 6*z2[i]
		out[i] += 29*v - prev[i]
		prev[i] = v
	}
}

func chainSplit(dst, src []float32, i, b, size, n int) {
	at := i * n
	lo, mid, hi := dst[at:][:n], dst[at+size:][:n], dst[at+2*size:][:n]
	if splitOdd(lo, mid, hi, src[at:][:n], oddRadix{b, b}, b/2+1, b/2+1) {
		centerRow(lo, mid, hi, b)
	}
}

func (p *chainRows) run(r *rowData, w *rowWork, j int) (stats chainStats) {
	h, n := p.h, r.n
	size := h * n
	single.SGEMM(p.product, p.left, w.b[j], h+h/chainTile*chainChecks, r.k, n, r.k)
	for base := 0; base < h; base += chainTile {
		for i := chainInner; i < chainTile; i++ {
			chainSplit(w.dst, p.product, base+i, 127, size, n)
		}
		check := (h + base/chainTile*chainChecks) * n
		for side := range 2 {
			extra := (base + chainInner + (2-side)*h) * n
			single.SGEMM(p.verify[side*chainLen*n:][:chainLen*n], p.outerMatrix, w.dst[extra:][:chainExtra*n], chainLen, chainExtra, n, chainExtra)
			clear(p.previous)
			for t := side * chainLen; t < (side+1)*chainLen; t++ {
				ix := base + 3*t
				for z := range 3 {
					chainSplit(w.dst, p.product, ix+z, chainBase(3*t+z), size, n)
				}
				at := ix * n
				x, y, z := w.dst[at:], w.dst[at+size:], w.dst[at+2*size:]
				chainUpdate(p.verify[t*n:][:n], p.previous, x, y, x[n:], y[n:], z[n:], x[2*n:], y[2*n:], z[2*n:])
			}
		}
		actual := p.product[check:][:chainChecks*n]
		if sameCheckRow(actual, p.verify) {
			continue
		}
		dec := chainColumn{p: p, r: r, dst: w.dst, stats: &stats, base: base, j: j}
		for c := range n {
			var d [2][chainLen]int
			active := 0
			for side := range 2 {
				idx := side*chainLen*n + c
				for t := range chainLen {
					x := int(actual[idx]) - int(p.verify[idx])
					active |= x
					d[side][t] = x
					idx += n
				}
			}
			if active != 0 {
				dec.col = c
				dec.repair(&d)
			}
		}
	}
	return
}
