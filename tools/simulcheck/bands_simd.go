//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Check a lane at a group boundary using exact integer division.
func bandScalar(p *bandPlan, out, src []float32, lane int) bool {
	v, h := p.r, p.h
	delta := int(src[h+lane])
	alert := false
	for i, g := lane, 0; i < h; i, g = i+p.q, g+1 {
		z := int(src[i])
		r := centeredOdd(z, v.b)
		a := (z - r) / v.b
		s := centeredOdd(a, v.c)
		t := (a - s) / v.c
		out[i], out[i+h], out[i+2*h] = float32(r), float32(s), float32(t)
		delta -= v.low[g]*r + v.mid[g]*s
		peak := max(oddAbs(r), oddAbs(s), oddAbs(t))
		if p.fixedDigits {
			peak = oddAbs(z)
		}
		alert = alert || peak > int(p.thresholds[i])
	}
	p.flags[lane] = 0
	if alert || delta != 0 {
		p.flags[lane] = 1
		return true
	}
	return false
}

func (p *bandPlan) run(r *rowData, w *rowWork, j int, pair []float32, wide bool) (st bandStats) {
	if p.width == 0 {
		st.fallback = true
		single.SGEMM(w.dst, w.expanded, pair, r.m, r.k, (r.n+1)/2, r.k)
		unfoldColumns(w.dst, r.m, r.n)
		return
	}
	single.SGEMM(w.dst, w.expanded, p.packed, r.m, r.k, p.width, r.k)
	// Expanding backwards is disjoint after the first row since 2*q<=h.
	for row := r.m - 1; row >= 0; row-- {
		src := w.dst[row*p.width:][:p.width]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		dst := w.dst[row*r.n:][:r.n]
		var alert bool
		if wide {
			alert = splitBands4(p, dst, src)
		} else {
			alert = splitBands1(p, dst, src)
		}
		if alert {
			for lane, excess := range p.flags {
				if excess > 0 {
					p.revisit(j, row, lane, src, dst, &st)
				}
			}
		}
	}
	return
}

func init() { bandsMethods = makeBands }

func makeBands(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var lanes, broad [benchpair.Changes]*lanePlan
	var aligned, short [benchpair.Changes]*bandPlan
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		lanes[j], broad[j] = r.lanePlan(j, masks, false), r.lanePlan(j, masks, true)
		aligned[j], short[j] = r.bandPlan(j, masks, true), r.bandPlan(j, masks, false)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("lanes", w.dst, func(j int) { lanes[j].run(r, w, j, cols[j]) }),
		r.verify("broad", w.dst, func(j int) { broad[j].run(r, w, j, cols[j]) }),
		r.verify("bands", w.dst, func(j int) { aligned[j].run(r, w, j, cols[j], true) }),
		r.verify("single", w.dst, func(j int) { aligned[j].run(r, w, j, cols[j], false) }),
		r.verify("narrow", w.dst, func(j int) { short[j].run(r, w, j, cols[j], true) }),
	}
}
