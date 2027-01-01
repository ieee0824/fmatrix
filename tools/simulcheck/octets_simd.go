//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type octetMode int

const (
	octetShort octetMode = iota
	octetFull
	octetInteger
)

func (p *octetPlan) run(dst, left []float32, mode octetMode) (slow int) {
	m, k, h := p.m, p.k, p.h
	single.SGEMM(dst, left, p.packed, m, k, 3*h, k)
	for row := m - 1; row >= 0; row-- {
		src := dst[row*3*h:][:3*h]
		if row == 0 {
			copy(p.scratch, src)
			src = p.scratch
		}
		out := dst[row*8*h:][:8*h]
		switch mode {
		case octetShort:
			slow += splitOctets(out, src, h, p.good)
		case octetFull:
			splitOctetsFull(out, src, h, nil)
		case octetInteger:
			for i := range h {
				octetAt(out, src, i, h)
			}
		default:
			panic("octet mode")
		}
	}
	return
}
func init() { octetsMethods = makeOctets }

func makeOctets(r *rowData) []single.Method {
	w := r.work(r.m)
	ref := r.referenceLoop(w)
	p := r.powersPlan()
	var oct [benchpair.Changes]*octetPlan
	var cols, raw, duet [benchpair.Changes][]float32
	for j := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		raw[j] = make([]float32, 2*p.k*p.h)
		p.raw.expandRight(raw[j], p.right[j], p.h)
		duet[j] = make([]float32, 2*p.k*p.h)
		p.table.expandRight(duet[j], p.right[j], p.h)
		oct[j] = r.octetsPlan(j)
	}
	variant := func(name string, mode octetMode) single.Method {
		return r.verify(name, w.dst, func(j int) { oct[j].run(w.dst, w.expanded, mode) })
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("powers", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, raw[j], true, powersFloat) }),
		r.verify("shift", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, raw[j], true, powersShift) }),
		r.verify("duet", w.dst, func(j int) { p.run(j, w.dst, w.expanded, duet[j], false) }),
		variant("octets", octetShort), variant("full", octetFull), variant("integer", octetInteger),
	}
}
