//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
)

func (p *joinedPlan) runJoined(w *rowWork, j int, square bool) (s coupleStats) {
	h, rows, k, span := p.h, p.rows, p.k, p.span
	if p.peak >= p.v.a {
		s.fallback = true
		single.SGEMM(w.dst, w.expanded, w.b[j], rows*2, k, 3*h, k)
		return
	}
	single.SGEMM(w.dst, p.pairs, p.packed[j], rows, k, p.width, k)
	if p.separate {
		single.SGEMM(p.check, p.pairs, p.aux[j], rows, k, span, k)
	}
	for row := rows - 1; row >= 0; row-- {
		raw := w.dst[row*p.width:][:p.width]
		// Expanding from the bottom protects lower addresses. Copy
		// the current row when its own write would destroy an input.
		if row*(3*h-p.width) < p.width {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		x, y := w.dst[row*3*h:][:3*h], w.dst[(row+rows)*3*h:][:3*h]
		wx, wy := p.bound[row], p.bound[rows+row]
		var alert bool
		if square {
			alert = splitCoupleSquare(p.couplePlan, x, y, raw, wx, wy)
		} else {
			alert = splitCoupleMax(p.couplePlan, x, y, raw, wx, wy)
		}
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
				p.repair(j, row, i, x, y, raw, false, &s)
			}
		}
		checks := raw[2*h:]
		if p.separate {
			checks = p.check[row*span:][:span]
		}
		if p.mismatch(x, y, checks) {
			p.fixChecks(j, row, x, y, raw, checks, &s)
		}
	}
	return
}

func init() { joinedMethods = makeJoined }

func makeJoined(r *rowData) []single.Method {
	w := r.work(r.m)
	a, b := r.couplePlan(false), r.couplePlan(true)
	j, s, f := r.joinedPlan(false, false), r.joinedPlan(true, false), r.joinedPlan(false, true)
	return append(coupleControls(r, w),
		r.verify("couple", w.dst, func(i int) { a.run(w, i, coupleNormal) }),
		r.verify("extra", w.dst, func(i int) { b.run(w, i, coupleNormal) }),
		r.verify("joined", w.dst, func(i int) { j.runJoined(w, i, false) }),
		r.verify("short", w.dst, func(i int) { s.runJoined(w, i, false) }),
		r.verify("split", w.dst, func(i int) { f.runJoined(w, i, false) }),
		r.verify("square", w.dst, func(i int) { j.runJoined(w, i, true) }),
	)
}
