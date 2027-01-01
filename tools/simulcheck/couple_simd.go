//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type coupleMode int

const (
	coupleNormal coupleMode = iota
	coupleSquare
	coupleWhole
	coupleOne
)

func (p *couplePlan) run(w *rowWork, j int, mode coupleMode) (s coupleStats) {
	h, rows, k, span := p.h, p.rows, p.k, p.span
	if p.peak >= p.v.a {
		s.fallback = true
		single.SGEMM(w.dst, w.expanded, w.b[j], rows*2, k, 3*h, k)
		return
	}
	single.SGEMM(w.dst, p.pairs, p.packed[j], rows, k, 2*h, k)
	if span > 0 {
		single.SGEMM(p.check, w.expanded[rows*k:], p.aux[j], rows, k, span, k)
	}
	for row := rows - 1; row >= 0; row-- {
		raw := w.dst[row*2*h:][:2*h]
		if row < 2 {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		x, y := w.dst[row*3*h:][:3*h], w.dst[(row+rows)*3*h:][:3*h]
		wx, wy := p.bound[row], p.bound[rows+row]
		unit := p.v.t == 1
		var alert bool
		switch {
		case mode == coupleSquare:
			if unit {
				alert = splitCoupleSquareUnit(p, x, y, raw, wx, wy)
			} else {
				alert = splitCoupleSquare(p, x, y, raw, wx, wy)
			}
		case mode == coupleOne:
			if unit {
				alert = splitCoupleOneUnit(p, x, y, raw, wx, wy)
			} else {
				alert = splitCoupleOne(p, x, y, raw, wx, wy)
			}
		default:
			if unit {
				alert = splitCoupleMaxUnit(p, x, y, raw, wx, wy)
			} else {
				alert = splitCoupleMax(p, x, y, raw, wx, wy)
			}
		}
		whole := mode == coupleWhole
		if alert {
			for i, ok := range p.good {
				if ok != 0 {
					continue
				}
				s.local++
				if !scaledFinite(raw[i]) {
					s.miss++
				}
				if !scaledFinite(raw[i+h]) {
					s.miss++
				}
				p.repair(j, row, i, x, y, raw, whole, &s)
			}
		}
		if span > 0 {
			checks := p.check[row*span:][:span]
			if coupleMismatch(y[:h], checks, p.v.m) {
				p.repairChecks(j, row, x, y, raw, checks, whole, &s)
			}
		}
	}
	return
}

func init() { coupleMethods = makeCouple }

func coupleControls(r *rowData, w *rowWork) []single.Method {
	ref := r.referenceLoop(w)
	p, f, l := r.powersPlan(), r.fifthPlan(), r.laddersPlan(2, false)
	ok := readPowersLeft(w.left, p.left, p.k)
	var cols, power, base, fb [benchpair.Changes][]float32
	fa := make([]float32, f.half*f.k)
	f.table.expandLeft(fa, f.left)
	for j, x := range w.b {
		cols[j] = axisFold(x, r.k, r.n)
		power[j] = make([]float32, 2*p.h*p.k)
		base[j] = make([]float32, 2*p.h*p.k)
		p.rightTable(ok, powersFloat).expandRight(power[j], p.right[j], p.h)
		p.table.expandRight(base[j], p.right[j], p.h)
		fb[j] = make([]float32, 4*f.h*f.k)
		f.table.expandRight(fb[j], f.right[j], f.h)
	}
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("powers", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, power[j], ok, powersFloat) }),
		r.verify("duet", w.dst, func(j int) { p.run(j, w.dst, w.expanded, base[j], false) }),
		r.verify("fifth", w.dst, func(j int) { f.run(j, w.dst, fa, fb[j], false) }),
		r.verify("ladders", w.dst, func(j int) { l.run(w, j, false, false) }),
	}
}

func makeCouple(r *rowData) []single.Method {
	w := r.work(r.m)
	a, b := r.couplePlan(false), r.couplePlan(true)
	variant := func(name string, plan *couplePlan, mode coupleMode) single.Method {
		return r.verify(name, w.dst, func(j int) { plan.run(w, j, mode) })
	}
	return append(coupleControls(r, w),
		variant("couple", a, coupleNormal), variant("square", a, coupleSquare), variant("one", a, coupleOne),
		variant("whole", a, coupleWhole), variant("extra", b, coupleNormal),
	)
}
