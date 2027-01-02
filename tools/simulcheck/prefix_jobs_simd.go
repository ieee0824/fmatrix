//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"simd"
)

// The earlier norm test has a hard limit of 8192 terms. Use its original
// kernel on complete consecutive panels. Both operands are prepared in
// panel order so each panel gets a compact leading dimension. Only the
// first partial result can be written directly to the destination.
type prefixPanel struct {
	source *normPlan
	work   rowWork
}

func (r *rowData) prefixPanels(dst []float32) []prefixPanel {
	var out []prefixPanel
	var tmp, raw []float32
	for start := 0; start < r.k; start += twistMax {
		k := min(twistMax, r.k-start)
		u := rowData{m: r.m, k: k, n: r.n, a: make([]int8, r.m*k)}
		for i := range r.m {
			copy(u.a[i*k:][:k], r.a[i*r.k+start:][:k])
		}
		for j, b := range r.b {
			u.b[j] = b[start*r.n:][:k*r.n]
		}
		p := u.normPlan(false, r.m)
		if start == 0 {
			raw = p.raw
		} else {
			p.raw = raw[:len(p.raw)]
		}
		d := dst
		if start > 0 {
			if tmp == nil {
				tmp = make([]float32, len(dst))
			}
			d = tmp
		}
		out = append(out, prefixPanel{p, rowWork{expanded: axisFloat(u.a), dst: d}})
	}
	return out
}

func prefixAccumulate(out, x []float32) {
	w := simd.Float32s{}.Len()
	i := 0
	for ; i+w <= len(out); i += w {
		simd.LoadFloat32s(out[i:]).Add(simd.LoadFloat32s(x[i:])).Store(out[i:])
	}
	for ; i < len(out); i++ {
		out[i] += x[i]
	}
}

func runPrefixPanels(p []prefixPanel, j int, mode normMode) (s normStats) {
	for i := range p {
		v := &p[i]
		r := v.source.run(&v.work, j, mode)
		if i > 0 {
			prefixAccumulate(p[0].work.dst, v.work.dst)
		}
		s.alerts += r.alerts
		s.recovered += r.recovered
		s.bad += r.bad
		s.extra += r.extra
		s.repairs += r.repairs
	}
	return
}

type prefixVariant struct {
	name string
	plan *prefixPlan
}

func (r *rowData) prefixVariants() []prefixVariant {
	ordinary, mixed := r.prefixInputs(false), r.prefixInputs(true)
	return []prefixVariant{
		{"prefix", ordinary.plan(r.a, false, false, false)},
		{"fixed", ordinary.plan(r.a, true, false, false)},
		{"mix", mixed.plan(r.a, false, false, false)},
		{"shortcut", mixed.plan(r.a, false, true, false)},
		{"stack", ordinary.plan(r.a, false, false, true)},
	}
}

func init() { prefixMethods = makePrefix }

func makePrefix(r *rowData) []single.Method {
	w := r.partWork()
	ref := r.referenceLoop(w)
	pairs := r.pairsWithin(w, prefixMax)
	groups := r.prefixPanels(w.dst)
	methods := []single.Method{
		ref,
		r.verify("pair", w.dst, func(j int) { pairs.run(w, j, false) }),
		r.verify("screen", w.dst, func(j int) { pairs.run(w, j, true) }),
		r.verify("norms", w.dst, func(j int) { runPrefixPanels(groups, j, normRecoded) }),
		r.verify("each", w.dst, func(j int) { runPrefixPanels(groups, j, normEach) }),
	}
	for _, v := range r.prefixVariants() {
		methods = append(methods, r.verify(v.name, w.dst, func(j int) { v.plan.run(w, j) }))
	}
	return methods
}
