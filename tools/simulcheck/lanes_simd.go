//go:build goexperiment.simd

package main

import (
	"simd"

	"fmatrix/internal/single"
)

// Check |observed|-limit once per output row. Both digit bounds were
// proved at packing time, with room for rounded reciprocal estimates.
func splitLanes(p *lanePlan, out, src []float32) bool {
	h, q, pk := p.h, p.q, p.packet
	w := simd.Float32s{}.Len()
	bias := simd.BroadcastFloat32s(1.5 * (1 << 23))
	neg := simd.BroadcastFloat32s(-float32(pk.b))
	u, v := simd.BroadcastFloat32s(1.0/float32(pk.b)), simd.BroadcastFloat32s(1.0/float32(pk.b*pk.b))
	clear(p.verify)
	var f, g simd.Float32s
	failed := false
	power := 1
	for start := 0; start < h; start += q {
		count := min(h-start, q)
		lo, mid, hi := out[start:][:count], out[h+start:][:count], out[2*h+start:][:count]
		raw, limit, check := src[start:][:count], p.limits[start:][:count], p.verify[:count]
		lowWeight, midWeight := -power*pk.u, power
		l, m := simd.BroadcastFloat32s(float32(lowWeight)), simd.BroadcastFloat32s(float32(midWeight))
		i := 0
		end := count - count%(2*w)
		for ; i < end; i += 2 * w {
			x, y := simd.LoadFloat32s(raw[i:]), simd.LoadFloat32s(raw[i+w:])
			a, b := x.MulAdd(u, bias).Sub(bias), y.MulAdd(u, bias).Sub(bias)
			c, d := x.MulAdd(v, bias).Sub(bias), y.MulAdd(v, bias).Sub(bias)
			rx, ry := a.MulAdd(neg, x), b.MulAdd(neg, y)
			sx, sy := c.MulAdd(neg, a), d.MulAdd(neg, b)
			rx.Store(lo[i:])
			ry.Store(lo[i+w:])
			sx.Store(mid[i:])
			sy.Store(mid[i+w:])
			c.Store(hi[i:])
			d.Store(hi[i+w:])
			sx.MulAdd(m, rx.MulAdd(l, simd.LoadFloat32s(check[i:]))).Store(check[i:])
			sy.MulAdd(m, ry.MulAdd(l, simd.LoadFloat32s(check[i+w:]))).Store(check[i+w:])
			f = f.Max(x.Abs().Sub(simd.LoadFloat32s(limit[i:])))
			g = g.Max(y.Abs().Sub(simd.LoadFloat32s(limit[i+w:])))
		}
		for ; i < count; i++ {
			z := int(raw[i])
			x := centeredOdd(z, pk.b)
			a := (z - x) / pk.b
			y := centeredOdd(a, pk.b)
			lo[i], mid[i], hi[i] = float32(x), float32(y), float32((a-y)/pk.b)
			check[i] += float32(x*lowWeight + y*midWeight)
			failed = failed || oddAbs(z) > int(limit[i])
		}
		power *= pk.m
	}
	var excess [16]float32
	f.Max(g).Store(excess[:])
	for i := range w {
		failed = failed || excess[i] > 0
	}
	return failed
}

// The backward expansion is safe for all rows after row zero since
// 2*(h+q)<=3*h. Preserve row zero across the expansion.
func (p *lanePlan) run(r *rowData, w *rowWork, j int, pair []float32) (st peakStats) {
	if p.stripePlan == nil {
		single.SGEMM(w.dst, w.expanded, pair, r.m, r.k, (r.n+1)/2, r.k)
		unfoldColumns(w.dst, r.m, r.n)
		return
	}
	single.SGEMM(w.dst, w.expanded, p.packed, r.m, r.k, p.width, r.k)
	for row := r.m - 1; row >= 0; row-- {
		v := w.dst[row*p.width:][:p.width]
		if row == 0 {
			copy(p.scratch, v)
			v = p.scratch
		}
		dst := w.dst[row*r.n:][:r.n]
		failed := splitLanes(p, dst, v)
		if failed {
			p.flagRow(v, j, row, &st)
		}
		got := v[p.h:]
		if failed || !sameCheckRow(p.verify, got) {
			p.finishRow(r, j, row, dst, got, &st)
		}
	}
	return
}
