//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"simd"
)

func splitEleven(p *elevenPlan, dst, src []float32, n int) bool {
	h, w := p.h, simd.Float32s{}.Len()
	bias := simd.BroadcastFloat32s(1.5 * (1 << 23))
	u := simd.BroadcastFloat32s(scaledBack / elevenLo)
	uv := simd.BroadcastFloat32s(scaledBack / (elevenLo * elevenMid))
	inv := simd.BroadcastFloat32s(scaledBack)
	nb, nc := simd.BroadcastFloat32s(-elevenLo), simd.BroadcastFloat32s(-elevenMid)
	b, c := simd.BroadcastFloat32s(-5), simd.BroadcastFloat32s(-25)
	invHigh, base := simd.BroadcastFloat32s(1.0/128), simd.BroadcastFloat32s(128)
	limit := simd.BroadcastFloat32s(float32(elevenLo - n))
	ok := simd.BroadcastInt32s(-1)
	i := 0
	for ; i+w <= h; i += w {
		z0 := simd.LoadFloat32s(src[0*h+i:])
		a0 := z0.MulAdd(u, bias).Sub(bias)
		x0 := a0.MulAdd(nb, z0.Mul(inv))
		x0.Store(dst[0*h+i:])
		y0 := z0.MulAdd(uv, bias).Sub(bias)
		y0.MulAdd(nc, a0).Store(dst[4*h+i:])
		y0.Store(dst[7*h+i:])
		z1 := simd.LoadFloat32s(src[1*h+i:])
		a1 := z1.MulAdd(u, bias).Sub(bias)
		x1 := a1.MulAdd(nb, z1.Mul(inv))
		x1.Store(dst[1*h+i:])
		y1 := z1.MulAdd(uv, bias).Sub(bias)
		y1.MulAdd(nc, a1).Store(dst[5*h+i:])
		y1.Store(dst[8*h+i:])
		z2 := simd.LoadFloat32s(src[2*h+i:])
		a2 := z2.MulAdd(u, bias).Sub(bias)
		x2 := a2.MulAdd(nb, z2.Mul(inv))
		x2.Store(dst[2*h+i:])
		y2 := z2.MulAdd(uv, bias).Sub(bias)
		y2.MulAdd(nc, a2).Store(dst[6*h+i:])
		y2.Store(dst[9*h+i:])
		z3 := simd.LoadFloat32s(src[3*h+i:])
		a3 := z3.MulAdd(u, bias).Sub(bias)
		x3 := a3.MulAdd(nb, z3.Mul(inv))
		x3.Store(dst[3*h+i:])
		t := y2.MulAdd(c, y1.MulAdd(b, a3.Sub(y0)))
		y3 := t.MulAdd(invHigh, bias).Sub(bias)
		y3.Store(dst[10*h+i:])
		f := x0.Abs().Less(limit).And(x1.Abs().Less(limit)).And(x2.Abs().Less(limit)).And(x3.Abs().Less(limit)).And(t.Equal(y3.Mul(base))).ToInt32s()
		f.Store(p.good[i:])
		ok = ok.And(f)
	}
	var flags [16]int32
	ok.Store(flags[:])
	fail := false
	for j := range w {
		fail = fail || flags[j] == 0
	}
	for ; i < h; i++ {
		p.good[i] = -1
		if !p.tail(dst, src, i, n) {
			fail = true
			p.good[i] = 0
		}
	}
	return fail
}

func (p *elevenPlan) run(w *rowWork, j int) (s sidonStats) {
	h, k, m := p.h, p.k, len(p.masks.weight)
	single.SGEMM(w.dst, w.expanded, p.packed, m, k, 4*h, k)
	for row := m - 1; row >= 0; row-- {
		src := w.dst[row*4*h:][:4*h]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*11*h:][:11*h]
		if splitEleven(p, dst, src, p.masks.weight[row]) {
			p.repair(j, row, dst, src, &s)
		}
	}
	return
}

func (p *sidonPlan) run(w *rowWork, j int, whole bool) (s sidonStats) {
	width, n, k, m := p.width, 3*p.h, p.k, len(p.m.weight)
	single.SGEMM(w.dst, w.expanded, p.packed, m, k, width, k)
	for row := m - 1; row >= 0; row-- {
		src := w.dst[row*width:][:width]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*n:][:n]
		radii := p.radii[p.m.weight[row]*p.q:][:p.q]
		var alert bool
		if p.code.distance == 6 {
			alert = splitSidon(p, dst, src, radii)
		} else {
			alert = splitSidonCubic(p, dst, src, radii)
		}
		if alert {
			p.repair(j, row, dst, src, radii, whole, &s)
		}
	}
	return
}
