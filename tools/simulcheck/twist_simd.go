//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

const twistTile = 96

func (p *twistPlan) run(w *rowWork, j, block int, eager, whole bool) (s twistStats) {
	h := p.h
	s.sections = len(p.parts)
	for base := 0; base < p.m; base += block {
		rows := min(block, p.m-base)
		s.blocks++
		size := 2 * rows * h
		for i, part := range p.parts {
			single.SGEMM(p.raw[i*size:][:size], w.expanded[base*p.k+part.begin:], p.packed[j][2*h*part.begin:],
				rows, part.end-part.begin, 2*h, p.k)
		}
		for r := range rows {
			row := base + r
			dst := w.dst[row*5*h:][:5*h]
			var inputs [3][]float32
			src := inputs[:s.sections]
			bound := 0
			for i, part := range p.parts {
				src[i] = p.raw[i*size+2*h*r:][:2*h]
				bound = max(bound, part.weights[row])
			}
			var alert bool
			if bound > 1919 {
				clear(p.good)
				alert = true
			} else if eager {
				alert = splitTwistEager(p, dst, src)
			} else {
				alert = splitTwist(p, dst, src)
			}
			if alert {
				p.repair(row, j, dst, w.expanded[row*p.k:][:p.k], src, whole, &s)
			}
		}
	}
	return
}

// Every part is exact at base 4096. The simple path limits support
// to 2047. The screened path permits 3583 and checks |low| <= 512.
type partPairs struct {
	k, m, n        int
	simple, screen []segment
	packed         [benchpair.Changes][]float32
	raw            []float32
}

func (r *rowData) partPairs(w *rowWork) *partPairs {
	return r.pairsWithin(w, twistMax)
}

func (r *rowData) pairsWithin(w *rowWork, depthLimit int) *partPairs {
	if r.n%2 != 0 {
		panic("two-column sections")
	}
	p := &partPairs{k: r.k, m: r.m, n: r.n, raw: make([]float32, r.m*r.n/2)}
	p.simple = equalSegments(r.a, r.m, r.k, twistDepth, depthLimit)
	for _, d := range p.simple {
		if d.peak > 2047 {
			p.simple = equalSegments(r.a, r.m, r.k, 2047, depthLimit)
			break
		}
	}
	p.screen = equalSegments(r.a, r.m, r.k, 4096, depthLimit)
	for _, d := range p.screen {
		if d.peak > 3583 {
			p.screen = nil
			break
		}
	}
	for j, b := range w.b {
		p.packed[j] = axisFold(b, r.k, r.n)
	}
	return p
}

func (p *partPairs) run(w *rowWork, j int, screen bool) (s twistStats) {
	parts := p.simple
	if screen {
		if p.screen == nil {
			s = p.run(w, j, false)
			s.fallback = true
			return
		}
		parts = p.screen
	}
	h := p.n / 2
	s.sections = len(parts)
	s.blocks = 1
	bad := false
	for index, d := range parts {
		single.SGEMM(p.raw, w.expanded[d.begin:], p.packed[j][d.begin*h:], p.m, d.end-d.begin, h, p.k)
		for row := range p.m {
			src := p.raw[row*h:][:h]
			dst := w.dst[row*p.n:][:p.n]
			if index == 0 && !screen {
				twoRowsTo(dst[:h], dst[h:], src)
			} else if screen {
				bad = twistPairsChecked(dst[:h], dst[h:], src, index != 0) || bad
			} else {
				twistPairsAdd(dst[:h], dst[h:], src)
			}
		}
	}
	if bad {
		s = p.run(w, j, false)
		s.fallback = true
		s.macs += int64(p.k) * int64(p.m*h)
	}
	return
}

func (r *rowData) partWork() *rowWork {
	w := &rowWork{dst: make([]float32, r.m*r.n), expanded: axisFloat(r.a)}
	for j, b := range r.b {
		w.b[j] = axisFloat(b)
	}
	return w
}

func init() { twistMethods = makeTwist }
func makeTwist(r *rowData) []single.Method {
	w := r.partWork()
	ref := r.referenceLoop(w)
	p, c := r.twistPlan(false), r.twistPlan(true)
	pairs := r.partPairs(w)
	variant := func(name string, plan *twistPlan, block int, eager, whole bool) single.Method {
		return r.verify(name, w.dst, func(j int) { plan.run(w, j, block, eager, whole) })
	}
	return []single.Method{
		ref,
		r.verify("pair", w.dst, func(j int) { pairs.run(w, j, false) }),
		r.verify("screen", w.dst, func(j int) { pairs.run(w, j, true) }),
		variant("twist", p, p.m, false, false), variant("eager", p, p.m, true, false),
		variant("plain", c, c.m, false, false), variant("tiles", p, twistTile, false, false),
		variant("direct", p, p.m, false, true),
	}
}
