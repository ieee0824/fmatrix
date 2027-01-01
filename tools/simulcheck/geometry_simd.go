//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { geometryMethods = makeGeometry }

func (in *geoInputs) prepareLeft(r *rowData, w *rowWork, g gramScratch) {
	if r.m%3 != 0 {
		return
	}
	for i := range r.m {
		masks := in.a[i*in.words:][:in.words]
		geoMaskLine(masks, r.a[i*r.k:], r.k, 1)
	}
	g.prepare(w.expanded, 2*(r.m/3), r.k, true, in.gramLeft)
}

func (in *geoInputs) prepareRight(r *rowData, w *rowWork, g gramScratch, j int) {
	if r.m%3 != 0 {
		return
	}
	for col := range r.n {
		geoMaskLine(in.b[j][col*in.words:][:in.words], r.b[j][col:], r.k, r.n)
	}
	g.prepare(w.b[j], r.k, r.n, false, in.gramRight[j])
}

func (p *geoPlan) run(r *rowData, w *rowWork, in *geoInputs, j int, local bool) (st geoStats) {
	if p.fallback {
		st.fallback = true
		r.product2(w.dst, w.pair, w.b[j])
		return
	}
	single.SGEMM(p.product, p.left, w.b[j], r.m/3, p.k, p.n, p.k)
	threshold := 76
	if p.channels == diamondGeometry {
		threshold = 68
	}
	if p.channels == octetGeometry {
		threshold = 56
	}
	index := 0
	for i := range p.q {
		for col := 0; col < p.n; col += geoSpan {
			d := p.block(i, col, min(col+geoSpan, p.n), w.dst)
			var value int64
			var peak int
			var ok bool
			switch p.channels {
			case plainGeometry:
				value, peak, ok = geoSquare(&d)
			case diamondGeometry:
				value, peak, ok = geoDiamond(&d)
			case octetGeometry:
				value, peak, ok = geoOctet(&d)
			}
			if !ok {
				value, peak = p.rescan(&d, in, j, i, col, &st)
			}
			bound := threshold
			if ok && p.channels == octetGeometry {
				bound *= bound
			}
			p.hot[index] = peak >= bound
			index++
			st.energy += value
		}
	}
	st.initial = st.energy
	st.expected = gramDot(in.gramLeft, in.gramRight[j])
	if st.energy > st.expected {
		panic("geometry energy exceeds truth")
	}
	if local && st.energy < st.expected {
		p.probe(in, j, w.dst, threshold, &st)
	}
	if st.energy != st.expected {
		r.product2(w.dst, w.pair, w.b[j])
		st.fallback = true
	}
	return
}

func makeGeometry(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	gram := gramScratch{make([]float32, r.k*max(2*r.m/3, r.n)), make([]float32, r.k*r.k)}
	in := r.geoInputs()
	in.prepareLeft(r, w, gram)
	peak := r.peakPlan(false)
	square, diamond, octet := r.geometry(1), r.geometry(2), r.geometry(4)
	rebuild, work := r.geometry(2), r.geoInputs()
	var cols [benchpair.Changes][]float32
	for j := range r.b {
		in.prepareRight(r, w, gram, j)
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("peak", w.dst, func(j int) { peak.run(r, w, j) }),
		r.verify("retry", w.dst, func(j int) { square.run(r, w, in, j, false) }),
		r.verify("square", w.dst, func(j int) { square.run(r, w, in, j, true) }),
		r.verify("diamond", w.dst, func(j int) { diamond.run(r, w, in, j, true) }),
		r.verify("octet", w.dst, func(j int) { octet.run(r, w, in, j, true) }),
		r.verify("rebuild", w.dst, func(j int) {
			rebuild.pack(r)
			work.prepareLeft(r, w, gram)
			work.prepareRight(r, w, gram, j)
			rebuild.run(r, w, work, j, true)
		}),
	}
}
