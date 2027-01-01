//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func (p *normPlan) run(w *rowWork, j int, mode normMode) (s normStats) {
	block := len(p.raw) / (2 * p.h * len(p.parts))
	for base := 0; base < p.m; base += block {
		rows := min(block, p.m-base)
		size := 2 * p.h * rows
		for i, part := range p.parts {
			single.SGEMM(p.raw[i*size:][:size], w.expanded[base*p.k+part.begin:], p.packed[j][2*p.h*part.begin:],
				rows, part.end-part.begin, 2*p.h, p.k)
		}
		for i := range rows {
			row := base + i
			var buffers [3][]float32
			input := buffers[:len(p.parts)]
			maxWeight := 0
			for d, part := range p.parts {
				input[d] = p.raw[d*size+2*p.h*i:][:2*p.h]
				maxWeight = max(maxWeight, part.weights[row])
			}
			bound := p.v.limit(maxWeight, mode)
			out := w.dst[row*5*p.h:][:5*p.h]
			var alert bool
			switch mode {
			case normFive:
				alert = splitNormFive(p, out, input, bound)
			case normEach:
				alert = splitNormEach(p, out, input, bound)
			case normRecoded:
				alert = splitNormRecoded(p, out, input, bound)
			case normRaw:
				alert = splitNormRaw(p, out, input, bound)
			default:
				panic("unknown norm mode")
			}
			if alert {
				p.repair(input, out, w.expanded[row*p.k:][:p.k], row, j, &s)
			}
		}
	}
	return
}

func init() { normsMethods = makeNorms }
func makeNorms(r *rowData) []single.Method {
	w := r.partWork()
	ref := r.referenceLoop(w)
	p, b, t := r.normPlan(false, r.m), r.normPlan(true, r.m), r.normPlan(false, twistTile)
	pairs, old := r.partPairs(w), r.twistPlan(false)
	variant := func(name string, plan *normPlan, mode normMode) single.Method {
		return r.verify(name, w.dst, func(j int) { plan.run(w, j, mode) })
	}
	return []single.Method{
		ref,
		r.verify("pair", w.dst, func(j int) { pairs.run(w, j, false) }),
		r.verify("screen", w.dst, func(j int) { pairs.run(w, j, true) }),
		r.verify("twist", w.dst, func(j int) { old.run(w, j, r.m, false, false) }),
		r.verify("eager", w.dst, func(j int) { old.run(w, j, r.m, true, false) }),
		variant("norms", p, normRecoded), variant("rawsum", p, normRaw),
		variant("five", p, normFive), variant("each", p, normEach),
		variant("wider", b, normRecoded), variant("tiles", t, normRecoded),
	}
}
